package com.bacalderonmorales.agentharness

import android.annotation.SuppressLint
import android.app.Activity
import android.content.pm.ApplicationInfo
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.webkit.ConsoleMessage
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat

class MainActivity : Activity() {
    private lateinit var root: FrameLayout
    private lateinit var webView: WebView
    private lateinit var overlay: LinearLayout
    private lateinit var overlayTitle: TextView
    private lateinit var overlayText: TextView
    private lateinit var overlaySpinner: ProgressBar
    private lateinit var overlayButton: Button
    private var loadedUrl: String? = null
    private var loaded = false
    private var serverError = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val edgeToEdge = Build.VERSION.SDK_INT >= Build.VERSION_CODES.R
        WindowCompat.setDecorFitsSystemWindows(window, !edgeToEdge)
        if (edgeToEdge) {
            window.statusBarColor = Color.TRANSPARENT
            window.navigationBarColor = Color.TRANSPARENT
            WindowCompat.getInsetsController(window, window.decorView).apply {
                isAppearanceLightStatusBars = false
                isAppearanceLightNavigationBars = false
            }
        }

        root = FrameLayout(this).apply { setBackgroundColor(BG) }
        webView = WebView(this).apply {
            setBackgroundColor(BG)
            visibility = View.INVISIBLE
        }
        configureWebView()
        root.addView(
            webView,
            FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT),
        )
        overlay = buildOverlay()
        root.addView(
            overlay,
            FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT),
        )
        setContentView(root)

        if (edgeToEdge) {
            ViewCompat.setOnApplyWindowInsetsListener(root) { view, insets ->
                val bars = insets.getInsets(
                    WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.ime(),
                )
                view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                insets
            }
        }

        waitForServer()
    }

    private fun waitForServer() {
        serverError = false
        loaded = false
        showOverlay("Starting Agent Harness", "Preparing the on-device runtime.\nThis takes a moment the first time.", busy = true, showButton = false)
        val runtime = (application as HarnessApp).server
        Thread({
            val url = runtime.awaitUrl(60_000)
            val err = runtime.error
            runOnUiThread {
                if (url != null && err == null) {
                    loadedUrl = url
                    webView.loadUrl(url)
                } else {
                    serverError = true
                    showOverlay(
                        "Could not start",
                        err ?: "The harness runtime did not start in time.",
                        busy = false,
                        showButton = true,
                    )
                }
            }
        }, "ah-wait-server").start()
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun configureWebView() {
        if ((applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE) != 0) {
            WebView.setWebContentsDebuggingEnabled(true)
        }
        webView.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            setSupportZoom(false)
            builtInZoomControls = false
            displayZoomControls = false
            textZoom = 100
            mediaPlaybackRequiresUserGesture = true
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            cacheMode = WebSettings.LOAD_DEFAULT
            safeBrowsingEnabled = true
        }
        webView.isVerticalScrollBarEnabled = false
        webView.overScrollMode = View.OVER_SCROLL_NEVER
        webView.webViewClient = object : WebViewClient() {
            override fun onPageFinished(view: WebView?, url: String?) {
                loaded = true
                overlay.visibility = View.GONE
                webView.visibility = View.VISIBLE
            }

            override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                val target = request?.url?.toString() ?: return false
                return !(target.startsWith("http://127.0.0.1:") || target.startsWith("http://localhost:"))
            }

            override fun onReceivedError(view: WebView?, request: WebResourceRequest?, error: WebResourceError?) {
                if (request?.isForMainFrame == true) {
                    showOverlay(
                        "Could not load the interface",
                        error?.description?.toString() ?: "The local page failed to load.",
                        busy = false,
                        showButton = true,
                    )
                }
            }
        }
        webView.webChromeClient = object : WebChromeClient() {
            override fun onConsoleMessage(message: ConsoleMessage?): Boolean {
                if (message != null) {
                    Log.d("AgentHarnessWeb", "${message.message()} (${message.sourceId()}:${message.lineNumber()})")
                }
                return false
            }
        }
    }

    private fun showOverlay(title: String, detail: String, busy: Boolean, showButton: Boolean) {
        overlay.visibility = View.VISIBLE
        overlayTitle.text = title
        overlayText.text = detail
        overlaySpinner.visibility = if (busy) View.VISIBLE else View.GONE
        overlayButton.visibility = if (showButton) View.VISIBLE else View.GONE
        overlayButton.text = if (serverError) "Try again" else "Reload"
    }

    private fun buildOverlay(): LinearLayout {
        val pad = dp(28)
        val layout = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setPadding(pad, pad, pad, pad)
            setBackgroundColor(BG)
            visibility = View.GONE
        }
        val mark = TextView(this).apply {
            text = "›_"
            setTextColor(PRIMARY)
            typeface = Typeface.MONOSPACE
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 44f)
            gravity = Gravity.CENTER
        }
        layout.addView(mark)
        overlayTitle = TextView(this).apply {
            setTextColor(TEXT)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 20f)
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
            gravity = Gravity.CENTER
            setPadding(0, dp(10), 0, 0)
        }
        layout.addView(overlayTitle)
        overlayText = TextView(this).apply {
            setTextColor(MUTED)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
            gravity = Gravity.CENTER
            setLineSpacing(dp(2).toFloat(), 1f)
            setPadding(0, dp(10), 0, 0)
        }
        layout.addView(overlayText)
        overlaySpinner = ProgressBar(this).apply {
            indeterminateTintList = android.content.res.ColorStateList.valueOf(PRIMARY)
            setPadding(0, dp(18), 0, 0)
        }
        layout.addView(overlaySpinner, LinearLayout.LayoutParams(dp(36), dp(36)))
        overlayButton = Button(this).apply {
            text = "Try again"
            isAllCaps = false
            setTextColor(BG)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
            background = GradientDrawable().apply {
                shape = GradientDrawable.RECTANGLE
                cornerRadius = dp(24).toFloat()
                setColor(PRIMARY)
            }
            setPadding(dp(22), dp(10), dp(22), dp(10))
            minHeight = 0
            minimumHeight = 0
            setOnClickListener {
                val runtime = (application as HarnessApp).server
                if (serverError) {
                    webView.visibility = View.INVISIBLE
                    runtime.retry()
                    waitForServer()
                } else {
                    val target = loadedUrl
                    if (target != null) {
                        loaded = false
                        showOverlay("Loading Agent Harness", "Reconnecting to the local page.", busy = true, showButton = false)
                        webView.loadUrl(target)
                    }
                }
            }
        }
        layout.addView(overlayButton, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
            topMargin = dp(18)
        })
        return layout
    }

    private fun dp(value: Int): Int = (value * resources.displayMetrics.density).toInt()

    override fun onPause() {
        super.onPause()
        if (::webView.isInitialized) webView.onPause()
    }

    override fun onResume() {
        super.onResume()
        if (::webView.isInitialized) webView.onResume()
    }

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        if (!loaded || !::webView.isInitialized || webView.visibility != View.VISIBLE) {
            finish()
            return
        }
        webView.evaluateJavascript("(window.AHBack && window.AHBack() === true)") { result ->
            if (result != "true") finish()
        }
    }

    override fun onDestroy() {
        if (isFinishing && ::webView.isInitialized) {
            root.removeView(webView)
            webView.destroy()
        }
        super.onDestroy()
    }

    companion object {
        private val BG = Color.parseColor("#101018")
        private val TEXT = Color.parseColor("#F1F1F7")
        private val MUTED = Color.parseColor("#9A9AB0")
        private val PRIMARY = Color.parseColor("#B388FF")
    }
}
