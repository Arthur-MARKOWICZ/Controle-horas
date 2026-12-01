package com.controlehoras.app

import android.os.Bundle
import androidx.fragment.app.FragmentActivity
import androidx.activity.compose.setContent
import com.controlehoras.app.navigation.AppRoot
import com.controlehoras.app.ui.theme.ControleHorasTheme
import com.controlehoras.app.core.biometric.PromptCipherAuthenticator
import dagger.hilt.android.AndroidEntryPoint
import javax.inject.Inject

@AndroidEntryPoint
class MainActivity : FragmentActivity() {
    @Inject
    lateinit var promptAuthenticator: PromptCipherAuthenticator

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        promptAuthenticator.attach(this)
        setContent {
            ControleHorasTheme {
                AppRoot()
            }
        }
    }

    override fun onDestroy() {
        promptAuthenticator.detach(this)
        super.onDestroy()
    }
}
