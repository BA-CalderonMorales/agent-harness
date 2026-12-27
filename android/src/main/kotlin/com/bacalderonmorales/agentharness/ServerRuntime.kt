package com.bacalderonmorales.agentharness

import android.app.Application
import android.util.Base64
import android.util.Log
import java.io.File
import java.security.SecureRandom
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/**
 * Starts and owns the on-device Go server (packaged as libagent-harness.so).
 * The server listens on a random loopback port and prints its tokenized URL.
 */
class ServerRuntime(private val app: Application) {
    @Volatile
    var url: String? = null
        private set

    @Volatile
    var error: String? = null
        private set

    @Volatile
    private var ready = CountDownLatch(1)
    private var process: Process? = null
    private val logFile = File(app.filesDir, "serve.log")

    @Synchronized
    fun start() {
        if (process?.isAlive == true) return
        error = null
        url = null
        ready = CountDownLatch(1)
        Thread({ launch() }, "ah-server-start").apply { isDaemon = true }.start()
    }

    @Synchronized
    fun retry() {
        process?.destroy()
        process = null
        start()
    }

    fun awaitUrl(timeoutMs: Long): String? {
        ready.await(timeoutMs, TimeUnit.MILLISECONDS)
        return url
    }

    fun stop() {
        process?.destroy()
    }

    private fun launch() {
        val latch = ready
        try {
            val binary = File(app.applicationInfo.nativeLibraryDir, "libagent-harness.so")
            if (!binary.exists()) {
                fail(latch, "Harness runtime is missing (${binary.absolutePath}). Reinstall the app.")
                return
            }
            if (!binary.canExecute()) binary.setExecutable(true)
            if (!binary.canExecute()) {
                fail(latch, "Harness runtime is not executable in ${binary.parent}.")
                return
            }

            val home = app.filesDir
            val workspace = File(home, "workspace").apply { mkdirs() }
            val config = File(home, "config").apply { mkdirs() }
            val data = File(home, "data").apply { mkdirs() }
            val sessions = File(home, "sessions").apply { mkdirs() }
            val cache = app.cacheDir.apply { mkdirs() }
            val token = newToken()

            val command = listOf(
                binary.absolutePath,
                "serve",
                "--addr", "127.0.0.1:0",
                "--token", token,
                "--workspace", workspace.absolutePath,
                "--platform", "android",
                "--exit-on-stdin",
            )
            val pb = ProcessBuilder(command)
            pb.directory(workspace)
            pb.environment().apply {
                put("HOME", home.absolutePath)
                put("TMPDIR", cache.absolutePath)
                put("AGENT_HARNESS_CONFIG_HOME", config.absolutePath)
                put("XDG_CONFIG_HOME", config.absolutePath)
                put("XDG_DATA_HOME", data.absolutePath)
                put("AGENT_HARNESS_SESSION_DIR", sessions.absolutePath)
            }
            val proc = pb.start()
            process = proc

            Thread({
                try {
                    proc.errorStream.use { input -> logFile.outputStream().use { input.copyTo(it) } }
                } catch (t: Throwable) {
                    Log.w(TAG, "server log drain stopped", t)
                }
            }, "ah-server-log").apply { isDaemon = true }.start()

            val reader = proc.inputStream.bufferedReader()
            var line = reader.readLine()
            while (line != null && !line.startsWith("AH_SERVE_URL=")) line = reader.readLine()
            if (line == null) {
                val detail = logTail()
                fail(latch, "Harness server stopped before it was ready." + if (detail.isBlank()) "" else "\n\n$detail")
                return
            }
            url = line.removePrefix("AH_SERVE_URL=").trim()
            ready.countDown()

            // Keep draining stdout so the child process never blocks on a full pipe.
            Thread({
                try {
                    reader.use { it.forEachLine { _ -> } }
                } catch (_: Throwable) {
                }
            }, "ah-server-out").apply { isDaemon = true }.start()

            val code = proc.waitFor()
            if (error == null) {
                Log.w(TAG, "Harness server exited with code $code")
                if (url != null) error = "Harness server stopped (exit $code). Reopen the app to restart it."
            }
        } catch (t: Throwable) {
            fail(latch, t.message ?: t.javaClass.simpleName)
        }
    }

    private fun fail(latch: CountDownLatch, message: String) {
        if (error == null) error = message
        process?.destroy()
        process = null
        latch.countDown()
    }

    private fun logTail(): String {
        return try {
            if (logFile.exists()) logFile.readText().takeLast(1600) else ""
        } catch (_: Throwable) {
            ""
        }
    }

    private fun newToken(): String {
        val bytes = ByteArray(24)
        SecureRandom().nextBytes(bytes)
        return Base64.encodeToString(bytes, Base64.URL_SAFE or Base64.NO_WRAP or Base64.NO_PADDING)
    }

    companion object {
        private const val TAG = "AgentHarnessServer"
    }
}
