package com.cauce.app

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import com.cauce.core.sync.SyncScheduler
import com.cauce.core.ui.CauceTheme

class CauceActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            CauceTheme {
                CauceNavHost()
            }
        }
    }

    /** Opening the app pulls (alarmas SPEC 2.9), at most once a minute (D23). */
    override fun onStart() {
        super.onStart()
        SyncScheduler.syncOnForeground(applicationContext)
    }
}
