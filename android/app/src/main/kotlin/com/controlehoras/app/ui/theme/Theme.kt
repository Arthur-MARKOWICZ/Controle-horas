package com.controlehoras.app.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val Navy = Color(0xFF03112B)
private val Blue = Color(0xFF1D4ED8)

private val ColorScheme = lightColorScheme(
    primary = Blue,
    onPrimary = Color.White,
    secondary = Navy,
)

@Composable
fun ControleHorasTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = ColorScheme, content = content)
}
