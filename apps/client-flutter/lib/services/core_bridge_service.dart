import 'dart:convert';
import 'dart:io';

import 'package:cryptography/cryptography.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;

import '../models/vpn_models.dart';
import 'api_client.dart' show createDirectHttpClient;
import 'envelope_crypto.dart';

class CoreStartReport {
  final String engineMode; // native_vpn | ipc:* | in_memory_verified
  final int outboundCount;
  final String summary;

  CoreStartReport({
    required this.engineMode,
    required this.outboundCount,
    required this.summary,
  });
}

/// Unified native VPN & core bridge across Windows (IPC service), Android (VpnService),
/// iOS (NEPacketTunnelProvider), and macOS (NetworkExtension System Extension).
/// Decrypted sing-box configurations stay strictly in memory and never touch disk.
class CoreBridgeService {
  static const _nativeChannel = MethodChannel('com.swiftbird.vpn/native');

  final String ipcBaseUrl;
  final EnvelopeCrypto _crypto = EnvelopeCrypto();
  final http.Client _ipcClient = createDirectHttpClient();
  Process? _desktopCoreProc;

  CoreBridgeService({this.ipcBaseUrl = 'http://127.0.0.1:17899'});

  Future<Map<String, dynamic>?> _getIpcHealth() async {
    try {
      final resp = await _ipcClient
          .get(Uri.parse('$ipcBaseUrl/healthz'))
          .timeout(const Duration(milliseconds: 450));
      if (resp.statusCode == 200) {
        return jsonDecode(resp.body) as Map<String, dynamic>;
      }
    } catch (_) {}
    return null;
  }

  static String _shellQuotePosix(String value) => "'${value.replaceAll("'", "'\\''")}'";

  static const _expectedCoreVersion = 2;

  Future<void> _ensureDesktopCoreRunning({bool requireAdmin = false}) async {
    if (!Platform.isWindows && !Platform.isMacOS) return;

    final appDir = File(Platform.resolvedExecutable).parent.path;
    final sep = Platform.pathSeparator;
    final coreName = Platform.isWindows ? 'swiftbird-core.exe' : 'swiftbird-core';
    final singBoxName = Platform.isWindows ? 'sing-box.exe' : 'sing-box';
    var coreExe = File('$appDir$sep$coreName');
    var singBoxExe = File('$appDir$sep$singBoxName');
    if (Platform.isMacOS && !await coreExe.exists()) {
      final resDir = '${File(appDir).parent.path}${sep}Resources';
      final resCore = File('$resDir$sep$coreName');
      if (await resCore.exists()) {
        coreExe = resCore;
        singBoxExe = File('$resDir$sep$singBoxName');
      }
    }

    final health = await _getIpcHealth();
    final isAdmin = (health?['admin'] as bool?) ?? false;
    final runningCoreVersion = (health?['core_version'] as num?)?.toInt() ?? 0;
    final runningSingBoxPath = (health?['singbox_path'] as String?) ?? '';
    final isStaleCore = health != null &&
        (runningCoreVersion < _expectedCoreVersion ||
            (await singBoxExe.exists() &&
                runningSingBoxPath.isNotEmpty &&
                runningSingBoxPath != singBoxExe.path));

    if (health != null && !isStaleCore && (!requireAdmin || isAdmin)) return;

    // Replace an older/stale helper (e.g. left running after overwriting .app) or upgrade to admin for TUN.
    if (health != null && (isStaleCore || (requireAdmin && !isAdmin))) {
      try {
        await _ipcClient
            .post(Uri.parse('$ipcBaseUrl/shutdown'))
            .timeout(const Duration(seconds: 2));
      } catch (_) {}
      if (Platform.isMacOS && isStaleCore) {
        try {
          await Process.run('pkill', ['-f', 'swiftbird-core']);
          await Process.run('pkill', ['-f', 'sing-box']);
        } catch (_) {}
      }
      _desktopCoreProc = null;
      await Future.delayed(const Duration(milliseconds: 450));
    }

    if (!await coreExe.exists()) return;

    final args = <String>['-addr', '127.0.0.1:17899'];
    if (await singBoxExe.exists()) {
      args.addAll(['-singbox', singBoxExe.path]);
    }
    try {
      if (requireAdmin) {
        if (Platform.isWindows) {
          final safeCore = coreExe.path.replaceAll("'", "''");
          final safeDir = appDir.replaceAll("'", "''");
          final argList = args.map((a) => "'${a.replaceAll("'", "''")}'").join(',');
          await Process.run(
            'powershell',
            [
              '-NoProfile',
              '-WindowStyle',
              'Hidden',
              '-Command',
              "Start-Process -FilePath '$safeCore' -ArgumentList $argList -WorkingDirectory '$safeDir' -Verb RunAs",
            ],
            runInShell: false,
          );
        } else if (Platform.isMacOS) {
          final cmd = [
            _shellQuotePosix(coreExe.path),
            ...args.map(_shellQuotePosix),
          ].join(' ');
          final shellCmd = 'cd ${_shellQuotePosix(coreExe.parent.path)} && $cmd >/dev/null 2>&1 &';
          final appleEscaped = shellCmd.replaceAll('\\', '\\\\').replaceAll('"', '\\"');
          await Process.run(
            'osascript',
            ['-e', 'do shell script "$appleEscaped" with administrator privileges'],
            runInShell: false,
          );
        }
        for (var i = 0; i < 30; i++) {
          await Future.delayed(const Duration(milliseconds: 300));
          final h = await _getIpcHealth();
          if (h != null && ((h['admin'] as bool?) ?? false)) return;
        }
        throw Exception('虚拟网卡模式需要管理员权限，请在系统弹窗中授权后重试');
      } else {
        _desktopCoreProc = await Process.start(
          coreExe.path,
          args,
          workingDirectory: coreExe.parent.path,
          runInShell: false,
        );
        for (var i = 0; i < 16; i++) {
          await Future.delayed(const Duration(milliseconds: 150));
          if (await _getIpcHealth() != null) return;
        }
      }
    } catch (e) {
      if (requireAdmin) rethrow;
    }
  }

  Future<SimpleKeyPair> generateKeyPair() => _crypto.generateEphemeralKeyPair();

  Future<String> exportPubKeyB64(SimpleKeyPair kp) =>
      _crypto.exportPublicKeyBase64(kp);

  Future<String> getFriendlyDeviceName() async {
    if (Platform.isAndroid) {
      try {
        final model = await _nativeChannel.invokeMethod<String>('getDeviceModel');
        if (model != null && model.trim().isNotEmpty) return model.trim();
      } catch (_) {}
      return 'Android 手机';
    }
    if (Platform.isIOS) return 'iPhone';
    if (Platform.isMacOS) {
      final host = Platform.localHostname;
      return host.isEmpty || host == 'localhost' ? 'Mac' : host;
    }
    if (Platform.isWindows) {
      final host = Platform.localHostname;
      return host.isEmpty || host == 'localhost' ? 'Windows 电脑' : host;
    }
    return '桌面设备';
  }

  Future<bool> verifyFailoverManifest({
    required String manifestRaw,
    required String signatureB64,
    required String signingPubKeyB64,
  }) =>
      _crypto.verifySignedManifest(
        manifestRaw: manifestRaw,
        signatureB64: signatureB64,
        signingPubKeyB64: signingPubKeyB64,
      );

  Future<CoreStartReport> startTunnel({
    required AcquireConnectionResult acquired,
    required SimpleKeyPair clientKeyPair,
    String? expectedSigningPubKey,
    List<String> disallowedApps = const [],
  }) async {
    // 1. Always verify Ed25519 signature & decrypt X25519+AES-256-GCM strictly in memory
    final decryptedCfg = await _crypto.verifyAndDecryptInMemory(
      envelope: acquired.envelope,
      clientKeyPair: clientKeyPair,
      expectedSigningPubKeyB64: expectedSigningPubKey,
    );
    final outbounds = (decryptedCfg['outbounds'] as List<dynamic>? ?? const []);
    final configJson = jsonEncode(decryptedCfg);

    // 2. Android / iOS: hand in-memory config to native VPN extension via MethodChannel
    if (Platform.isAndroid || Platform.isIOS) {
      try {
        final prepared = await _nativeChannel.invokeMethod<bool>('prepareVpn') ?? false;
        if (!prepared) {
          throw Exception('系统 VPN 权限未授权，请允许 VPN 配置后重试');
        }
        await _nativeChannel.invokeMethod<bool>('startVpn', {
          'session_id': acquired.sessionId,
          'config_json': configJson,
          'disallowed_apps': disallowedApps,
        });
        return CoreStartReport(
          engineMode: 'native_vpn_${Platform.operatingSystem}',
          outboundCount: outbounds.length,
          summary: '已建立连接',
        );
      } on MissingPluginException {
        // Fallback in unit tests or headless environments
      }
    }

    // 3. Windows / macOS Desktop: ensure bundled swiftbird-core daemon is running, then send encrypted envelope
    final needAdmin = (Platform.isWindows || Platform.isMacOS) && acquired.proxyMode == 'tun';
    if (Platform.isWindows || Platform.isMacOS) {
      await _ensureDesktopCoreRunning(requireAdmin: needAdmin);
    }
    try {
      final privB64 = await _crypto.exportPrivateKeyBase64(clientKeyPair);
      final resp = await _ipcClient
          .post(
            Uri.parse('$ipcBaseUrl/start'),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({
              'session_id': acquired.sessionId,
              'mode': acquired.proxyMode,
              'apply_sysproxy': acquired.proxyMode == 'system_proxy',
              'client_priv_key': privB64,
              'signing_pub_key': expectedSigningPubKey ?? acquired.envelope.signingPubKey,
              'envelope': acquired.envelope.toJson(),
            }),
          )
          .timeout(const Duration(seconds: 12));
      if (resp.statusCode == 200) {
        final body = jsonDecode(resp.body) as Map<String, dynamic>;
        final eng = (body['engine_state'] as String?) ?? 'ipc_service';
        return CoreStartReport(
          engineMode: 'ipc:$eng',
          outboundCount: outbounds.length,
          summary: '已建立连接',
        );
      }
      final errBody = resp.body.isEmpty ? <String, dynamic>{} : jsonDecode(resp.body) as Map<String, dynamic>;
      final errMsg = (errBody['error'] as String?)?.trim() ?? '启动加速内核失败 (${resp.statusCode})';
      throw Exception(errMsg);
    } on SocketException {
      // Local daemon not running; surface clearly on desktop if bundled core exists
      if (Platform.isWindows || Platform.isMacOS) {
        throw Exception('未能连接到本地加速内核，请重试或重启客户端');
      }
    } on FormatException {
      throw Exception('本地加速内核响应异常');
    }

    return CoreStartReport(
      engineMode: 'in_memory_verified',
      outboundCount: outbounds.length,
      summary: '已建立连接',
    );
  }

  Future<bool> isNativeVpnRunning() async {
    if (Platform.isAndroid || Platform.isIOS) {
      try {
        final res = await _nativeChannel.invokeMapMethod<String, dynamic>('getVpnStatus');
        return (res?['running'] as bool?) ?? false;
      } catch (_) {}
    }
    return false;
  }

  /// Checks whether the underlying VPN process/service is actually running right now.
  /// Returns null only when IPC status could not be polled transiently (do not treat as dead).
  Future<({bool running, String lastError})?> getTunnelRuntimeStatus() async {
    if (Platform.isAndroid || Platform.isIOS) {
      try {
        final res = await _nativeChannel.invokeMapMethod<String, dynamic>('getVpnStatus');
        if (res != null) {
          return (
            running: (res['running'] as bool?) ?? false,
            lastError: (res['error'] as String?) ?? '',
          );
        }
      } catch (_) {}
      return null;
    }
    if (Platform.isWindows || Platform.isMacOS) {
      try {
        final resp = await _ipcClient
            .get(Uri.parse('$ipcBaseUrl/status'))
            .timeout(const Duration(milliseconds: 800));
        if (resp.statusCode == 200) {
          final body = jsonDecode(resp.body) as Map<String, dynamic>;
          return (
            running: (body['running'] as bool?) ?? false,
            lastError: (body['last_error'] as String?) ?? '',
          );
        }
      } catch (_) {}
      return null;
    }
    return null;
  }

  Future<({int txBytes, int rxBytes, bool supported})> getVpnStats() async {
    if (Platform.isAndroid) {
      try {
        final res = await _nativeChannel.invokeMapMethod<String, dynamic>('getVpnStats');
        if (res != null) {
          return (
            txBytes: (res['tx_bytes'] as num?)?.toInt() ?? 0,
            rxBytes: (res['rx_bytes'] as num?)?.toInt() ?? 0,
            supported: true,
          );
        }
      } catch (_) {}
      return (txBytes: 0, rxBytes: 0, supported: false);
    }
    if (Platform.isWindows || Platform.isMacOS) {
      try {
        final resp = await _ipcClient
            .get(Uri.parse('$ipcBaseUrl/stats'))
            .timeout(const Duration(milliseconds: 600));
        if (resp.statusCode == 200) {
          final body = jsonDecode(resp.body) as Map<String, dynamic>;
          final supported = (body['supported'] as bool?) ?? false;
          return (
            txBytes: (body['tx_bytes'] as num?)?.toInt() ?? 0,
            rxBytes: (body['rx_bytes'] as num?)?.toInt() ?? 0,
            supported: supported,
          );
        }
      } catch (_) {}
      return (txBytes: 0, rxBytes: 0, supported: false);
    }
    return (txBytes: 0, rxBytes: 0, supported: false);
  }

  Future<void> stopTunnel() async {
    if (Platform.isAndroid || Platform.isIOS) {
      try {
        await _nativeChannel.invokeMethod<bool>('stopVpn');
      } catch (_) {}
    }
    try {
      await _ipcClient
          .post(Uri.parse('$ipcBaseUrl/stop'))
          .timeout(const Duration(seconds: 2));
    } catch (_) {}
  }

  Future<void> disposeDesktopCore() async {
    if (Platform.isWindows || Platform.isMacOS) {
      try {
        await _ipcClient
            .post(Uri.parse('$ipcBaseUrl/shutdown'))
            .timeout(const Duration(seconds: 1));
      } catch (_) {}
    }
    if (_desktopCoreProc != null) {
      try {
        _desktopCoreProc!.kill();
      } catch (_) {}
      _desktopCoreProc = null;
    }
  }
}
