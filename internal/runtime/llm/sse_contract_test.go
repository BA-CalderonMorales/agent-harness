package llm

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

func TestReadSSEReconstructsFragmentedIndexedToolCalls(t *testing.T) {
	events := collectSSEEvents(t, context.Background(), fixtureBody(t, "fragmented-multi-tool.sse", 7))
	got := observeSSEEvents(events)

	if len(got.errors) != 0 {
		t.Fatalf("unexpected parser errors: %v", got.errors)
	}
	if want := []string{"chatcmpl-contract"}; !reflect.DeepEqual(got.starts, want) {
		t.Errorf("message starts = %#v, want %#v", got.starts, want)
	}
	if want := []string{"I will inspect ", "then update."}; !reflect.DeepEqual(got.text, want) {
		t.Errorf("text deltas = %#v, want %#v", got.text, want)
	}
	if want := []types.LLMToolUseDelta{
		{ID: "call_read", Name: "file_read", Delta: `{"path":"alpha.txt"}`},
		{ID: "call_write", Name: "write", Delta: `{"path":"beta.txt","content":"ok"}`},
	}; !reflect.DeepEqual(got.tools, want) {
		t.Errorf("tool deltas = %#v, want %#v", got.tools, want)
	}
	if want := []types.LLMMessageStop{{
		StopReason: "tool_calls",
		Model:      "fixture-model",
		Usage:      types.TokenUsage{InputTokens: 41, OutputTokens: 13},
	}}; !reflect.DeepEqual(got.stops, want) {
		t.Errorf("message stops = %#v, want %#v", got.stops, want)
	}
}

func TestReadSSEPreservesTextFinishMetadata(t *testing.T) {
	events := collectSSEEvents(t, context.Background(), fixtureBody(t, "text-finish.sse", 3))
	got := observeSSEEvents(events)

	if len(got.errors) != 0 {
		t.Fatalf("unexpected parser errors: %v", got.errors)
	}
	if want := []string{"done"}; !reflect.DeepEqual(got.text, want) {
		t.Errorf("text deltas = %#v, want %#v", got.text, want)
	}
	if want := []types.LLMMessageStop{{
		StopReason: "stop",
		Model:      "fixture-model",
		Usage:      types.TokenUsage{InputTokens: 3, OutputTokens: 1},
	}}; !reflect.DeepEqual(got.stops, want) {
		t.Errorf("message stops = %#v, want %#v", got.stops, want)
	}
}

func TestReadSSERejectsMalformedCompletedToolArguments(t *testing.T) {
	events := collectSSEEvents(t, context.Background(), fixtureBody(t, "malformed-tool-arguments.sse", 11))
	got := observeSSEEvents(events)

	if len(got.errors) != 1 {
		t.Fatalf("parser errors = %v, want one actionable error", got.errors)
	}
	assertErrorContains(t, got.errors[0], "tool call", "index 0", "call_bad", "invalid arguments JSON")
	if len(got.tools) != 0 {
		t.Errorf("malformed tool calls must not be emitted: %#v", got.tools)
	}
	if len(got.stops) != 0 {
		t.Errorf("malformed streams must not emit a successful stop: %#v", got.stops)
	}
}

func TestReadSSERejectsMalformedSSEJSON(t *testing.T) {
	events := collectSSEEvents(t, context.Background(), fixtureBody(t, "malformed-sse-json.sse", 5))
	got := observeSSEEvents(events)

	if len(got.errors) != 1 {
		t.Fatalf("parser errors = %v, want one actionable error", got.errors)
	}
	assertErrorContains(t, got.errors[0], "invalid SSE JSON")
	if len(got.stops) != 0 {
		t.Errorf("malformed streams must not emit a successful stop: %#v", got.stops)
	}
}

func TestReadSSECancellationInterruptsBlockedRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	body := newBlockingReadCloser()
	out := make(chan types.LLMEvent, 8)
	done := make(chan struct{})

	go func() {
		defer close(done)
		(&HTTPClient{}).readSSE(ctx, body, out)
	}()

	select {
	case <-body.started:
	case <-time.After(time.Second):
		t.Fatal("readSSE did not start reading")
	}
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		_ = body.Close()
		<-done
		t.Fatal("readSSE did not stop after context cancellation interrupted a blocked read")
	}

	got := observeSSEEvents(drainSSEEvents(out))
	if len(got.errors) != 1 {
		t.Fatalf("parser errors = %v, want context cancellation", got.errors)
	}
	if !errors.Is(got.errors[0], context.Canceled) {
		t.Errorf("parser error = %v, want context.Canceled", got.errors[0])
	}
	if !body.isClosed() {
		t.Error("response body was not closed after cancellation")
	}
}

// TestReadSSESurfacesOpenRouterReasoning pins the hosted wait-state fix:
// OpenRouter streams thinking as delta.reasoning (vLLM uses
// reasoning_content), and ignoring it left a free reasoning model silent
// for its whole 40-second thinking phase, then dumped the answer at once.
func TestReadSSESurfacesOpenRouterReasoning(t *testing.T) {
	body := strings.Join([]string{
		`data: {"id":"chatcmpl-reasoning","choices":[{"delta":{"reasoning":"Let me think "}}]}`,
		`data: {"id":"chatcmpl-reasoning","choices":[{"delta":{"reasoning":"about it."}}]}`,
		// A provider echoing both spellings must not double the preview.
		`data: {"id":"chatcmpl-reasoning","choices":[{"delta":{"reasoning":"Same text.","reasoning_content":"Same text."}}]}`,
		`data: {"id":"chatcmpl-reasoning","choices":[{"delta":{"content":"The answer."},"finish_reason":"stop"}]}`,
		`data: [DONE]`,
		``,
	}, "\n")

	got := observeSSEEvents(collectSSEEvents(t, context.Background(), io.NopCloser(strings.NewReader(body))))

	if len(got.errors) != 0 {
		t.Fatalf("unexpected parser errors: %v", got.errors)
	}
	if want := []string{"Let me think ", "about it.", "Same text."}; !reflect.DeepEqual(got.reasoning, want) {
		t.Errorf("reasoning deltas = %#v, want %#v", got.reasoning, want)
	}
	if want := []string{"The answer."}; !reflect.DeepEqual(got.text, want) {
		t.Errorf("text deltas = %#v, want %#v", got.text, want)
	}
	if len(got.stops) != 1 || got.stops[0].StopReason != "stop" {
		t.Errorf("message stops = %#v, want one stop", got.stops)
	}
}

// TestReadSSEFailsOnMidStreamRateLimit pins the OpenRouter streaming
// error shape: after HTTP 200, a rate limit arrives as an error object
// plus finish_reason "error". Treating it as a normal stop produced an
// empty response (or silently kept the partial text).
func TestReadSSEFailsOnMidStreamRateLimit(t *testing.T) {
	body := strings.Join([]string{
		`data: {"id":"cmpl-mid","choices":[{"delta":{"content":"partial "}}]}`,
		`data: {"id":"cmpl-mid","error":{"code":429,"message":"Rate limit exceeded","metadata":{"error_type":"rate_limit_exceeded","provider_code":"p1"}},"choices":[{"delta":{},"finish_reason":"error"}]}`,
		`data: [DONE]`,
		``,
	}, "\n")

	got := observeSSEEvents(collectSSEEvents(t, context.Background(), io.NopCloser(strings.NewReader(body))))
	if want := []string{"partial "}; !reflect.DeepEqual(got.text, want) {
		t.Errorf("text deltas = %#v, want the partial prose", got.text)
	}
	if len(got.errors) != 1 {
		t.Fatalf("errors = %v, want the mid-stream rate limit", got.errors)
	}
	msg := got.errors[0].Error()
	for _, want := range []string{"429", "Rate limit exceeded", "rate_limit_exceeded", "provider=p1"} {
		if !strings.Contains(msg, want) {
			t.Errorf("mid-stream error = %q, missing %q", msg, want)
		}
	}
	if len(got.stops) != 0 {
		t.Errorf("mid-stream error emitted a normal stop: %#v", got.stops)
	}
}

// TestReadSSEFailsOnErrorFinishReason covers providers that set
// finish_reason "error" without an error object.
func TestReadSSEFailsOnErrorFinishReason(t *testing.T) {
	body := strings.Join([]string{
		`data: {"id":"cmpl-err","choices":[{"delta":{"content":"partial"},"finish_reason":"error"}]}`,
		`data: [DONE]`,
		``,
	}, "\n")

	got := observeSSEEvents(collectSSEEvents(t, context.Background(), io.NopCloser(strings.NewReader(body))))
	if len(got.errors) != 1 {
		t.Fatalf("errors = %v, want finish_reason=error to fail the stream", got.errors)
	}
	if !strings.Contains(got.errors[0].Error(), "finish_reason=error") {
		t.Fatalf("error = %q, want finish_reason=error", got.errors[0])
	}
	if len(got.stops) != 0 {
		t.Errorf("finish_reason=error emitted a normal stop: %#v", got.stops)
	}
}

type sseObservation struct {
	starts    []string
	text      []string
	reasoning []string
	tools     []types.LLMToolUseDelta
	stops     []types.LLMMessageStop
	errors    []error
}

func observeSSEEvents(events []types.LLMEvent) sseObservation {
	var got sseObservation
	for _, event := range events {
		switch event := event.(type) {
		case types.LLMMessageStart:
			got.starts = append(got.starts, event.ID)
		case types.LLMTextDelta:
			got.text = append(got.text, event.Delta)
		case types.LLMReasoningDelta:
			got.reasoning = append(got.reasoning, event.Delta)
		case types.LLMToolUseDelta:
			got.tools = append(got.tools, event)
		case types.LLMMessageStop:
			got.stops = append(got.stops, event)
		case types.LLMError:
			got.errors = append(got.errors, event.Error)
		}
	}
	return got
}

func collectSSEEvents(t *testing.T, ctx context.Context, body io.ReadCloser) []types.LLMEvent {
	t.Helper()

	out := make(chan types.LLMEvent, 32)
	(&HTTPClient{}).readSSE(ctx, body, out)
	return drainSSEEvents(out)
}

func drainSSEEvents(events <-chan types.LLMEvent) []types.LLMEvent {
	var collected []types.LLMEvent
	for event := range events {
		collected = append(collected, event)
	}
	return collected
}

func fixtureBody(t *testing.T, name string, maxReadSize int) io.ReadCloser {
	t.Helper()

	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %q: %v", name, err)
	}
	return &fragmentedReadCloser{
		reader:      strings.NewReader(string(data)),
		maxReadSize: maxReadSize,
	}
}

type fragmentedReadCloser struct {
	reader      io.Reader
	maxReadSize int
}

func (r *fragmentedReadCloser) Read(p []byte) (int, error) {
	if len(p) > r.maxReadSize {
		p = p[:r.maxReadSize]
	}
	return r.reader.Read(p)
}

func (r *fragmentedReadCloser) Close() error {
	return nil
}

type blockingReadCloser struct {
	started   chan struct{}
	unblock   chan struct{}
	startOnce sync.Once
	closeOnce sync.Once
}

func newBlockingReadCloser() *blockingReadCloser {
	return &blockingReadCloser{
		started: make(chan struct{}),
		unblock: make(chan struct{}),
	}
}

func (r *blockingReadCloser) Read([]byte) (int, error) {
	r.startOnce.Do(func() { close(r.started) })
	<-r.unblock
	return 0, io.ErrClosedPipe
}

func (r *blockingReadCloser) Close() error {
	r.closeOnce.Do(func() { close(r.unblock) })
	return nil
}

func (r *blockingReadCloser) isClosed() bool {
	select {
	case <-r.unblock:
		return true
	default:
		return false
	}
}

func assertErrorContains(t *testing.T, err error, fragments ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("error is nil")
	}
	for _, fragment := range fragments {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("error %q does not contain %q", err, fragment)
		}
	}
}

// TestReadSSEIgnoresNvidiaReasoningContent pins the reasoning stream
// contract: GLM/DeepSeek/Nemotron thinking models interleave
// reasoning_content deltas with content deltas, and the parser must
// surface the reasoning as LLMReasoningDelta events while keeping the
// visible content and finish metadata intact.
func TestReadSSEIgnoresNvidiaReasoningContent(t *testing.T) {
	events := collectSSEEvents(t, context.Background(), fixtureBody(t, "nvidia-thinking.sse", 3))
	got := observeSSEEvents(events)

	if len(got.errors) != 0 {
		t.Fatalf("unexpected parser errors: %v", got.errors)
	}
	if want := []string{"The answer"}; !reflect.DeepEqual(got.text, want) {
		t.Errorf("text deltas = %#v, want %#v", got.text, want)
	}
	if len(got.reasoning) == 0 {
		t.Errorf("reasoning deltas = %#v, want at least one LLMReasoningDelta (reasoning_content must surface for the thinking badge)", got.reasoning)
	}
	if len(got.stops) != 1 {
		t.Fatalf("message stops = %#v, want exactly one stop", got.stops)
	}
	if got.stops[0].StopReason != "stop" || got.stops[0].Model != "nvidia/nemotron-3.5-lightning-30b-a3b" {
		t.Errorf("stop = %#v, want stop reason 'stop' with the nvidia model id", got.stops[0])
	}
	wantUsage := types.TokenUsage{InputTokens: 5, OutputTokens: 2}
	if got.stops[0].Usage != wantUsage {
		t.Errorf("usage = %#v, want %#v", got.stops[0].Usage, wantUsage)
	}
}

func TestReadSSEExtractsDecodeTPSFromLemonadeAndLlamaCpp(t *testing.T) {
	raw, err := os.ReadFile("testdata/contracts/lemonade/stream-text.http")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	parts := strings.SplitN(string(raw), "\n\n", 2)
	body := parts[0]
	if len(parts) == 2 {
		body = parts[1]
	}
	got := observeSSEEvents(collectSSEEvents(t, context.Background(), io.NopCloser(strings.NewReader(body))))
	if len(got.errors) != 0 || len(got.stops) != 1 {
		t.Fatalf("errors=%v stops=%v", got.errors, got.stops)
	}
	if tps := got.stops[0].Usage.DecodeTPS; tps < 5.5 || tps > 5.6 {
		t.Fatalf("lemonade DecodeTPS = %v, want ~5.53", tps)
	}

	llama := strings.Join([]string{
		`data: {"id":"cmpl-1","choices":[{"delta":{"content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":8},"timings":{"predicted_per_second":42.5}}`,
		`data: [DONE]`,
		``,
	}, "\n")
	got2 := observeSSEEvents(collectSSEEvents(t, context.Background(), io.NopCloser(strings.NewReader(llama))))
	if len(got2.errors) != 0 || len(got2.stops) != 1 {
		t.Fatalf("llama errors=%v stops=%v", got2.errors, got2.stops)
	}
	if tps := got2.stops[0].Usage.DecodeTPS; tps != 42.5 {
		t.Fatalf("llama DecodeTPS = %v, want 42.5", tps)
	}
}
