package com.bacalderonmorales.agentharness

import android.app.Application

class HarnessApp : Application() {
    lateinit var server: ServerRuntime
        private set

    override fun onCreate() {
        super.onCreate()
        server = ServerRuntime(this)
        server.start()
    }
}
