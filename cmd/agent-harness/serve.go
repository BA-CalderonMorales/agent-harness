package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/mobileweb"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
)

// runServe starts a token-protected localhost HTTP server that exposes
// the agent harness to the mobile web client. The Android app launches
// this same subcommand inside its own process sandbox; desktop users can
// run it to use the mobile client in a browser.
func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	addr := fs.String("addr", "127.0.0.1:0", "listen address (loopback is recommended)")
	token := fs.String("token", "", "shared API token (generated when empty)")
	workspace := fs.String("workspace", "", "workspace directory (default current directory)")
	platform := fs.String("platform", "desktop", "runtime platform label shown in the client")
	exitOnStdin := fs.Bool("exit-on-stdin", false, "exit when standard input closes (used by the Android wrapper)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *workspace == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		*workspace = cwd
	}
	workspaceAbs, err := filepath.Abs(*workspace)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(workspaceAbs, 0o755); err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}
	if err := os.Chdir(workspaceAbs); err != nil {
		return fmt.Errorf("enter workspace: %w", err)
	}
	if strings.TrimSpace(*token) == "" {
		*token, err = generateServeToken()
		if err != nil {
			return err
		}
	}

	app, err := newApp()
	if err != nil {
		return err
	}
	defer func() {
		if app.mcpManager != nil {
			_ = app.mcpManager.Close()
		}
	}()

	headless := tui.NewApp()
	app.tuiApp = headless
	app.activeTUI.Store(headless)
	defer app.activeTUI.Store(nil)

	firstRun := *platform == "android" && isFreshAndroidProfile()
	hub := newServeHub(app, headless, *platform, firstRun)
	hub.start()

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", *addr, err)
	}
	server := &http.Server{
		Handler:           hub.routes(mobileweb.Handler(), *token),
		ReadHeaderTimeout: 10 * time.Second,
	}
	url := fmt.Sprintf("http://%s/?token=%s", ln.Addr().String(), *token)
	fmt.Fprintf(os.Stdout, "AH_SERVE_URL=%s\n", url)
	fmt.Fprintf(os.Stderr, "agent-harness serve listening on %s (workspace %s)\n", ln.Addr().String(), workspaceAbs)

	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ln) }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	stdinDone := make(chan struct{}, 1)
	if *exitOnStdin {
		go func() {
			var buf [64]byte
			for {
				if _, err := os.Stdin.Read(buf[:]); err != nil {
					stdinDone <- struct{}{}
					return
				}
			}
		}()
	}

	select {
	case <-sigCh:
	case <-stdinDone:
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
	if app.session != nil && app.sessionManager != nil {
		_, _ = app.sessionManager.SaveCurrent()
	}
	return nil
}

// isFreshAndroidProfile reports whether the app has no saved settings and no
// provider environment overrides, so the built-in local-provider default
// points at loopback on the phone and is not reachable until the user
// connects a provider or a server on their network.
func isFreshAndroidProfile() bool {
	if os.Getenv("AH_PROVIDER") != "" || os.Getenv("AH_ENDPOINT_URL") != "" {
		return false
	}
	_, err := os.Stat(filepath.Join(config.ConfigHome(), "settings.json"))
	return errors.Is(err, os.ErrNotExist)
}

func generateServeToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate serve token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (h *serveHub) routes(static http.Handler, token string) http.Handler {
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	api := http.NewServeMux()
	api.HandleFunc("GET /state", h.handleState)
	api.HandleFunc("POST /chat", h.handleChat)
	api.HandleFunc("POST /cancel", h.handleCancel)
	api.HandleFunc("POST /approval", h.handleApproval)
	api.HandleFunc("POST /question", h.handleQuestion)
	api.HandleFunc("POST /sessions/new", h.handleSessionNew)
	api.HandleFunc("POST /sessions/select", h.handleSessionSelect)
	api.HandleFunc("POST /sessions/delete", h.handleSessionDelete)
	api.HandleFunc("POST /settings", h.handleSetting)
	api.HandleFunc("GET /providers", h.handleProviders)
	api.HandleFunc("POST /login/models", h.handleLoginModels)
	api.HandleFunc("POST /connect", h.handleConnect)
	api.HandleFunc("GET /logs", h.handleLogs)
	root.Handle("/api/", http.StripPrefix("/api", requireServeToken(api, token)))
	root.Handle("/", static)
	return serveSecurityHeaders(root)
}

func requireServeToken(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-AH-Token")
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func serveSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(r *http.Request, dst any) error {
	body := io.LimitReader(r.Body, 2<<20)
	dec := json.NewDecoder(body)
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}

func writeSSEHeaders(w http.ResponseWriter) http.Flusher {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	return flusher
}

func writeServeEvent(w http.ResponseWriter, flusher http.Flusher, ev serveEvent) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return err
	}
	if flusher != nil {
		flusher.Flush()
	}
	return nil
}
