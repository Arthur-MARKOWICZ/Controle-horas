package com.controlehoras.app.core.network

import com.controlehoras.app.BuildConfig
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

/** Task 1.3: release must talk HTTPS only. */
class CleartextPolicyTest {
    private fun parse(path: String) =
        DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(File(path)).documentElement

    @Test
    fun `main network security config forbids cleartext by default`() {
        val base = parse("src/main/res/xml/network_security_config.xml").getElementsByTagName("base-config").item(0)
        assertEquals("false", base.attributes.getNamedItem("cleartextTrafficPermitted").nodeValue)
        // No domain may re-enable cleartext in the config every release build ships with.
        assertEquals(0, parse("src/main/res/xml/network_security_config.xml").getElementsByTagName("domain-config").length)
    }

    @Test
    fun `debug override only opens the emulator hosts`() {
        val domains = parse("src/debug/res/xml/network_security_config.xml").getElementsByTagName("domain")
        val hosts = (0 until domains.length).map { domains.item(it).textContent }.toSet()
        assertEquals(setOf("10.0.2.2", "localhost"), hosts)
    }

    @Test
    fun `manifest wires the config and disables backup`() {
        val application = parse("src/main/AndroidManifest.xml").getElementsByTagName("application").item(0).attributes
        assertEquals("@xml/network_security_config", application.getNamedItem("android:networkSecurityConfig").nodeValue)
        assertEquals("false", application.getNamedItem("android:allowBackup").nodeValue)
        assertEquals(null, application.getNamedItem("android:usesCleartextTraffic"))
    }

    @Test
    fun `release build config is https`() {
        if (!BuildConfig.DEBUG) assertTrue(BuildConfig.API_BASE_URL.startsWith("https://"))
    }

    @Test
    fun `base url always ends with a slash`() {
        assertTrue("https://example.com".asBaseUrl().toString().endsWith("/"))
        assertTrue("https://example.com/".asBaseUrl().toString().endsWith("/"))
    }
}
