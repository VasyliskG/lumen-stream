package ua.lumenstream.datasaver

import android.net.ConnectivityManager
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/** Tells whether the user asked the phone to save mobile data and the data is mobile now. */
class DataSaverModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("DataSaver")

    Function("isOn") {
      val network = appContext.reactContext?.getSystemService(ConnectivityManager::class.java)
      network != null &&
        network.isActiveNetworkMetered &&
        network.restrictBackgroundStatus == ConnectivityManager.RESTRICT_BACKGROUND_STATUS_ENABLED
    }
  }
}
