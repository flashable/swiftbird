package com.swiftbird.swiftbird_client

import android.app.Activity
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import androidx.core.content.FileProvider
import androidx.core.view.WindowCompat
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import java.io.File

class MainActivity : FlutterActivity() {
    companion object {
        private const val CHANNEL = "com.swiftbird.vpn/native"
        private const val REQ_VPN_PREPARE = 4091
    }

    private var pendingPrepareResult: MethodChannel.Result? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // True Edge-to-Edge immersive status & gesture navigation bar
        WindowCompat.setDecorFitsSystemWindows(window, false)
        @Suppress("DEPRECATION")
        window.statusBarColor = Color.TRANSPARENT
        @Suppress("DEPRECATION")
        window.navigationBarColor = Color.TRANSPARENT
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            window.isNavigationBarContrastEnforced = false
            window.isStatusBarContrastEnforced = false
        }
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)

        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL).setMethodCallHandler { call, result ->
            when (call.method) {
                "getDeviceModel" -> {
                    val mfr = Build.MANUFACTURER?.trim() ?: ""
                    val model = Build.MODEL?.trim() ?: "Android"
                    val friendly = if (mfr.isNotEmpty() && !model.startsWith(mfr, ignoreCase = true)) {
                        "${mfr.replaceFirstChar { it.uppercase() }} $model"
                    } else {
                        model
                    }
                    result.success(friendly)
                }
                "prepareVpn" -> {
                    val intent = VpnService.prepare(this)
                    if (intent == null) {
                        result.success(true)
                    } else {
                        pendingPrepareResult = result
                        startActivityForResult(intent, REQ_VPN_PREPARE)
                    }
                }
                "startVpn" -> {
                    val configJson = call.argument<String>("config_json") ?: ""
                    val disallowed = call.argument<List<String>>("disallowed_apps") ?: emptyList()
                    val intent = Intent(this, SwiftBirdVpnService::class.java).apply {
                        action = SwiftBirdVpnService.ACTION_START
                        putExtra(SwiftBirdVpnService.EXTRA_CONFIG_JSON, configJson)
                        putStringArrayListExtra(SwiftBirdVpnService.EXTRA_DISALLOWED_APPS, ArrayList(disallowed))
                    }
                    startForegroundService(intent)
                    result.success(true)
                }
                "stopVpn" -> {
                    val intent = Intent(this, SwiftBirdVpnService::class.java).apply {
                        action = SwiftBirdVpnService.ACTION_STOP
                    }
                    startService(intent)
                    result.success(true)
                }
                "openExternalUrl" -> {
                    val rawUrl = call.argument<String>("url")?.trim() ?: ""
                    if (rawUrl.isEmpty()) {
                        result.success(false)
                    } else {
                        try {
                            val intent = Intent(Intent.ACTION_VIEW, Uri.parse(rawUrl)).apply {
                                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                            }
                            startActivity(intent)
                            result.success(true)
                        } catch (_: Exception) {
                            result.success(false)
                        }
                    }
                }
                "getVpnStatus" -> {
                    result.success(
                        mapOf(
                            "running" to SwiftBirdVpnService.isRunning,
                            "tun_fd" to SwiftBirdVpnService.currentTunFd,
                            "platform" to "android"
                        )
                    )
                }
                "getVpnStats" -> {
                    val s = SwiftBirdVpnService.getTunnelStats()
                    // hev-socks5-tunnel TProxyGetStats(): [txPackets, txBytes, rxPackets, rxBytes]
                    val txBytes = if (s.size >= 2) s[1] else 0L
                    val rxBytes = if (s.size >= 4) s[3] else 0L
                    result.success(
                        mapOf(
                            "tx_bytes" to txBytes,
                            "rx_bytes" to rxBytes
                        )
                    )
                }
                "getAppInfo" -> {
                    try {
                        val pkgInfo = packageManager.getPackageInfo(packageName, 0)
                        val vCode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                            pkgInfo.longVersionCode.toInt()
                        } else {
                            @Suppress("DEPRECATION")
                            pkgInfo.versionCode
                        }
                        result.success(
                            mapOf(
                                "version_name" to (pkgInfo.versionName ?: "1.0.2"),
                                "version_code" to vCode
                            )
                        )
                    } catch (_: Exception) {
                        result.success(mapOf("version_name" to "1.0.2", "version_code" to 102))
                    }
                }
                "getUpdateDir" -> {
                    val dir = File(cacheDir, "updates")
                    if (!dir.exists()) dir.mkdirs()
                    result.success(dir.absolutePath)
                }
                "installApk" -> {
                    val path = call.argument<String>("path") ?: ""
                    val apkFile = File(path)
                    if (!apkFile.exists()) {
                        result.success(mapOf("started" to false, "error" to "安装包文件不存在"))
                        return@setMethodCallHandler
                    }
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && !packageManager.canRequestPackageInstalls()) {
                        val permIntent = Intent(
                            Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                            Uri.parse("package:$packageName")
                        ).apply {
                            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                        }
                        startActivity(permIntent)
                        result.success(mapOf("started" to false, "need_permission" to true))
                        return@setMethodCallHandler
                    }
                    try {
                        val uri = FileProvider.getUriForFile(this, "$packageName.fileprovider", apkFile)
                        val installIntent = Intent(Intent.ACTION_VIEW).apply {
                            setDataAndType(uri, "application/vnd.android.package-archive")
                            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION)
                        }
                        startActivity(installIntent)
                        result.success(mapOf("started" to true))
                    } catch (e: Exception) {
                        result.success(mapOf("started" to false, "error" to (e.message ?: "启动安装失败")))
                    }
                }
                else -> result.notImplemented()
            }
        }
    }

    @Deprecated("Required for VpnService.prepare callback")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == REQ_VPN_PREPARE) {
            pendingPrepareResult?.success(resultCode == Activity.RESULT_OK)
            pendingPrepareResult = null
        }
    }
}
