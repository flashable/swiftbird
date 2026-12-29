package com.swiftbird.swiftbird_client

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import hev.htproxy.TProxyService
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.InetSocketAddress
import java.net.Socket

/**
 * Native Android VpnService hosting real sing-box (libsingbox.so) + hev-socks5-tunnel (TUN -> SOCKS5).
 * Because addDisallowedApplication(packageName) excludes our own UID from the VPN route,
 * sing-box outbound connections bypass the TUN interface automatically with zero routing loop.
 * Decrypted sing-box configurations are streamed directly via stdin and never written to disk.
 */
class SwiftBirdVpnService : VpnService() {

    companion object {
        private const val TAG = "SwiftBirdVPN"
        const val ACTION_START = "com.swiftbird.vpn.ACTION_START"
        const val ACTION_STOP = "com.swiftbird.vpn.ACTION_STOP"
        const val EXTRA_CONFIG_JSON = "config_json"
        const val EXTRA_DISALLOWED_APPS = "disallowed_apps"
        const val CHANNEL_ID = "swiftbird_vpn_channel"
        const val NOTIFICATION_ID = 1001
        private const val LOCAL_MIXED_PORT = 17890

        @Volatile
        var isRunning: Boolean = false
            private set

        @Volatile
        var currentTunFd: Int = -1
            private set

        @Volatile
        private var statsActive: Boolean = false

        fun getTunnelStats(): LongArray {
            if (!statsActive) return longArrayOf(0L, 0L, 0L, 0L)
            return try {
                TProxyService.TProxyGetStats() ?: longArrayOf(0L, 0L, 0L, 0L)
            } catch (_: Exception) {
                longArrayOf(0L, 0L, 0L, 0L)
            }
        }
    }

    private var tunInterface: ParcelFileDescriptor? = null
    private var singBoxProcess: Process? = null
    private var tproxyStarted: Boolean = false
    private val workerLock = Any()

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopTunnel()
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_START -> {
                val configJson = intent.getStringExtra(EXTRA_CONFIG_JSON) ?: return START_NOT_STICKY
                val disallowed = intent.getStringArrayListExtra(EXTRA_DISALLOWED_APPS) ?: arrayListOf()
                Thread { startTunnel(configJson, disallowed) }.start()
                return START_STICKY
            }
        }
        return START_NOT_STICKY
    }

    private fun startTunnel(rawConfigJson: String, disallowedApps: List<String>) {
        synchronized(workerLock) {
            stopTunnelLocked()
            if (rawConfigJson.isBlank()) {
                return
            }

            ensureNotificationChannel()
            startForeground(NOTIFICATION_ID, buildNotification("飞羽加速连接中", "正在连接..."))

            // 1. Prepare in-memory sing-box config (strip tun inbound if present, ensure mixed:17890 exists)
            val safeConfig = prepareSingBoxConfig(rawConfigJson)
            val singBoxBin = File(applicationInfo.nativeLibraryDir, "libsingbox.so")
            if (!singBoxBin.exists()) {
                Log.e(TAG, "libsingbox.so missing at ${singBoxBin.absolutePath}")
                stopSelf()
                return
            }

            try {
                val pb = ProcessBuilder(singBoxBin.absolutePath, "run", "-c", "stdin")
                pb.directory(filesDir)
                pb.redirectErrorStream(true)
                val proc = pb.start()
                singBoxProcess = proc

                // Log sing-box stdout/stderr asynchronously
                Thread {
                    try {
                        proc.inputStream.bufferedReader().forEachLine { line ->
                            Log.w(TAG, "[sing-box] $line")
                        }
                    } catch (_: Exception) {
                    }
                }.start()

                // Stream decrypted config strictly over stdin (never touches disk)
                proc.outputStream.use { out ->
                    out.write(safeConfig.toByteArray(Charsets.UTF_8))
                    out.flush()
                }
            } catch (e: Exception) {
                Log.e(TAG, "Failed to start sing-box", e)
                stopTunnelLocked()
                stopSelf()
                return
            }

            // 2. Wait up to 15s for local mixed proxy port 17890 to become ready (covers cold-start rule-set fetch)
            if (!waitForLocalPort(LOCAL_MIXED_PORT, 15000)) {
                Log.e(TAG, "sing-box failed to open 127.0.0.1:$LOCAL_MIXED_PORT in time")
                stopTunnelLocked()
                stopSelf()
                return
            }
            Log.i(TAG, "sing-box ready on 127.0.0.1:$LOCAL_MIXED_PORT")

            // 3. Establish dual-stack Android TUN interface excluding our own app UID (blocks IPv6 & DNS leaks)
            val builder = Builder()
                .setSession("SwiftBird VPN")
                .setMtu(1400)
                .addAddress("172.19.0.1", 30)
                .addAddress("fdfe:dcba:9876::1", 126)
                .addDnsServer("1.1.1.1")
                .addRoute("0.0.0.0", 0)
                .addRoute("::", 0)

            try {
                builder.addDisallowedApplication(packageName)
                for (pkg in disallowedApps) {
                    if (pkg.isNotBlank()) builder.addDisallowedApplication(pkg)
                }
            } catch (e: Exception) {
                Log.w(TAG, "addDisallowedApplication warning: ${e.message}")
            }

            val pfd = builder.establish()
            if (pfd == null) {
                Log.e(TAG, "VpnService.Builder.establish() returned null")
                stopTunnelLocked()
                stopSelf()
                return
            }
            tunInterface = pfd
            currentTunFd = pfd.fd

            // 4. Start hev-socks5-tunnel forwarding TUN packets -> sing-box 127.0.0.1:17890
            try {
                val tproxyCfg = File(cacheDir, "tproxy.yml")
                tproxyCfg.writeText(
                    """
                    tunnel:
                      mtu: 1400
                    socks5:
                      port: $LOCAL_MIXED_PORT
                      address: 127.0.0.1
                      udp: 'udp'
                    misc:
                      task-stack-size: 81920
                    """.trimIndent(),
                    Charsets.UTF_8,
                )
                val ok = TProxyService.TProxyStartService(tproxyCfg.absolutePath, pfd.fd)
                if (!ok) {
                    Log.e(TAG, "TProxyStartService returned false")
                    stopTunnelLocked()
                    stopSelf()
                    return
                }
                tproxyStarted = true
                statsActive = true
                isRunning = true
                Log.i(TAG, "Tunnel active (tunFd=${pfd.fd})")

                val mgr = getSystemService(NotificationManager::class.java)
                mgr?.notify(NOTIFICATION_ID, buildNotification("飞羽加速已连接", "已连接"))
            } catch (e: Exception) {
                Log.e(TAG, "Failed to start hev-socks5-tunnel", e)
                stopTunnelLocked()
                stopSelf()
            }
        }
    }

    private fun prepareSingBoxConfig(rawJson: String): String {
        return try {
            val obj = JSONObject(rawJson)
            val inbounds = obj.optJSONArray("inbounds") ?: JSONArray()
            val filtered = JSONArray()
            var hasMixed = false
            for (i in 0 until inbounds.length()) {
                val inb = inbounds.optJSONObject(i) ?: continue
                if (inb.optString("type") == "tun") continue
                if (inb.optString("type") == "mixed") {
                    inb.put("listen", "127.0.0.1")
                    inb.put("listen_port", LOCAL_MIXED_PORT)
                    hasMixed = true
                }
                filtered.put(inb)
            }
            if (!hasMixed) {
                filtered.put(
                    JSONObject()
                        .put("type", "mixed")
                        .put("tag", "mixed-in")
                        .put("listen", "127.0.0.1")
                        .put("listen_port", LOCAL_MIXED_PORT),
                )
            }
            obj.put("inbounds", filtered)
            obj.toString()
        } catch (e: Exception) {
            Log.w(TAG, "prepareSingBoxConfig fallback: ${e.message}")
            rawJson
        }
    }

    private fun waitForLocalPort(port: Int, timeoutMs: Long): Boolean {
        val deadline = System.currentTimeMillis() + timeoutMs
        while (System.currentTimeMillis() < deadline) {
            val proc = singBoxProcess
            if (proc != null && !proc.isAlive) {
                Log.e(TAG, "sing-box exited early with code ${proc.exitValue()}")
                return false
            }
            try {
                Socket().use { s ->
                    s.connect(InetSocketAddress("127.0.0.1", port), 150)
                    return true
                }
            } catch (_: Exception) {
                try {
                    Thread.sleep(150)
                } catch (_: InterruptedException) {
                    return false
                }
            }
        }
        return false
    }

    private fun stopTunnel() {
        synchronized(workerLock) {
            stopTunnelLocked()
        }
    }

    private fun stopTunnelLocked() {
        isRunning = false
        statsActive = false
        currentTunFd = -1
        if (tproxyStarted) {
            try {
                TProxyService.TProxyStopService()
            } catch (_: Exception) {
            }
            tproxyStarted = false
        }
        try {
            tunInterface?.close()
        } catch (_: Exception) {
        }
        tunInterface = null
        try {
            singBoxProcess?.destroy()
        } catch (_: Exception) {
        }
        singBoxProcess = null
        try {
            stopForeground(STOP_FOREGROUND_REMOVE)
        } catch (_: Exception) {
        }
    }

    override fun onDestroy() {
        stopTunnel()
        super.onDestroy()
    }

    private fun ensureNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val mgr = getSystemService(NotificationManager::class.java)
            val channel = NotificationChannel(
                CHANNEL_ID,
                "飞羽加速连接状态",
                NotificationManager.IMPORTANCE_LOW,
            )
            mgr?.createNotificationChannel(channel)
        }
    }

    private fun buildNotification(title: String, text: String): Notification {
        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(this, CHANNEL_ID)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this)
        }
        return builder
            .setContentTitle(title)
            .setContentText(text)
            .setSmallIcon(android.R.drawable.ic_lock_lock)
            .setOngoing(true)
            .build()
    }
}
