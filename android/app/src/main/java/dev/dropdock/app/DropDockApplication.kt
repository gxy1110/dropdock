package dev.dropdock.app

import android.app.Application
import dev.dropdock.app.data.AppPreferences
import dev.dropdock.app.net.DropDockApi
import dev.dropdock.app.transfer.TransferEngine

class AppContainer(app: Application) {
    val prefs = AppPreferences(app)
    val api = DropDockApi()
    val transferEngine = TransferEngine(app, prefs, api)
}

class DropDockApplication : Application() {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer(this)
    }
}
