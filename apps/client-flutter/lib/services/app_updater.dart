import 'dart:io';

import 'package:cryptography/cryptography.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;

import 'api_client.dart' show createDirectHttpClient;

class AppVersionInfo {
  final String versionName;
  final int versionCode;
  final String arch;

  const AppVersionInfo({
    required this.versionName,
    required this.versionCode,
    this.arch = '',
  });
}

class UpdateDownloadProgress {
  final int receivedBytes;
  final int totalBytes;
  final String stage; // downloading | verifying | ready

  const UpdateDownloadProgress({
    required this.receivedBytes,
    required this.totalBytes,
    required this.stage,
  });

  double? get fraction => totalBytes > 0 ? (receivedBytes / totalBytes).clamp(0.0, 1.0) : null;
}

class UpdateInstallResult {
  final bool started;
  final bool needPermission;
  final String? error;

  const UpdateInstallResult({
    required this.started,
    this.needPermission = false,
    this.error,
  });
}

/// Lightweight cross-platform in-app updater for Android (.apk via FileProvider)
/// and Windows (.exe/.msi installer or .zip detached replace).
class AppUpdater {
  static const _channel = MethodChannel('com.swiftbird.vpn/native');
  static const fallbackVersionName = '1.0.5';
  static const fallbackVersionCode = 105;

  static String _fallbackArch() {
    if (Platform.isMacOS) {
      final ver = Platform.version.toLowerCase();
      if (ver.contains('arm64') || ver.contains('aarch64')) return 'arm64';
      if (ver.contains('x64') || ver.contains('x86_64') || ver.contains('amd64')) return 'x64';
    }
    return '';
  }

  static Future<AppVersionInfo> getAppInfo() async {
    final fallbackArch = _fallbackArch();
    if (Platform.isAndroid || Platform.isMacOS) {
      try {
        final res = await _channel.invokeMapMethod<String, dynamic>('getAppInfo');
        if (res != null) {
          final name = (res['version_name'] as String?)?.trim();
          final code = (res['version_code'] as num?)?.toInt();
          final arch = (res['arch'] as String?)?.trim().toLowerCase() ?? '';
          if (name != null && name.isNotEmpty && code != null && code > 0) {
            return AppVersionInfo(
              versionName: name,
              versionCode: code,
              arch: arch.isNotEmpty ? arch : fallbackArch,
            );
          }
        }
      } catch (_) {}
    }
    return AppVersionInfo(
      versionName: fallbackVersionName,
      versionCode: fallbackVersionCode,
      arch: fallbackArch,
    );
  }

  static Future<String> _resolveUpdateDir() async {
    if (Platform.isAndroid) {
      try {
        final dir = await _channel.invokeMethod<String>('getUpdateDir');
        if (dir != null && dir.isNotEmpty) return dir;
      } catch (_) {}
    }
    final dir = Directory('${Directory.systemTemp.path}${Platform.pathSeparator}swiftbird_update');
    if (!await dir.exists()) {
      await dir.create(recursive: true);
    }
    return dir.path;
  }

  static String _sanitizeFileName(String raw, String fallback) {
    final base = raw.trim().replaceAll(RegExp(r'[^A-Za-z0-9._-]'), '_');
    return base.isEmpty ? fallback : base;
  }

  static Future<String> downloadAndVerify({
    required String url,
    required String fileName,
    String expectedSha256 = '',
    int expectedBytes = 0,
    required void Function(UpdateDownloadProgress progress) onProgress,
  }) async {
    final dir = await _resolveUpdateDir();
    final safeName = _sanitizeFileName(
      fileName,
      Platform.isAndroid
          ? 'SwiftBird-update.apk'
          : Platform.isMacOS
              ? 'SwiftBird-update.dmg'
              : 'SwiftBird-update.exe',
    );
    final filePath = '$dir${Platform.pathSeparator}$safeName';
    final file = File(filePath);
    if (await file.exists()) {
      await file.delete();
    }

    final client = createDirectHttpClient();
    IOSink? sink;
    try {
      final req = http.Request('GET', Uri.parse(url));
      final resp = await client.send(req).timeout(const Duration(seconds: 30));
      if (resp.statusCode < 200 || resp.statusCode >= 300) {
        throw Exception('下载失败 (HTTP ${resp.statusCode})');
      }
      final total = resp.contentLength ?? expectedBytes;
      var received = 0;
      sink = file.openWrite();
      await for (final chunk in resp.stream) {
        sink.add(chunk);
        received += chunk.length;
        onProgress(UpdateDownloadProgress(
          receivedBytes: received,
          totalBytes: total,
          stage: 'downloading',
        ));
      }
      await sink.flush();
      await sink.close();
      sink = null;

      final cleanExpected = expectedSha256.trim().toLowerCase();
      if (cleanExpected.isNotEmpty) {
        onProgress(UpdateDownloadProgress(
          receivedBytes: received,
          totalBytes: total,
          stage: 'verifying',
        ));
        final bytes = await file.readAsBytes();
        final digest = await Sha256().hash(bytes);
        final actualHex = digest.bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join();
        if (actualHex != cleanExpected) {
          await file.delete();
          throw Exception('安装包校验失败（SHA-256 不匹配），请稍后重试');
        }
      }

      onProgress(UpdateDownloadProgress(
        receivedBytes: received,
        totalBytes: total > 0 ? total : received,
        stage: 'ready',
      ));
      return filePath;
    } catch (e) {
      if (sink != null) {
        try {
          await sink.close();
        } catch (_) {}
      }
      rethrow;
    } finally {
      client.close();
    }
  }

  static Future<UpdateInstallResult> installUpdate(String filePath) async {
    if (Platform.isAndroid) {
      try {
        final res = await _channel.invokeMapMethod<String, dynamic>('installApk', {'path': filePath});
        return UpdateInstallResult(
          started: (res?['started'] as bool?) ?? false,
          needPermission: (res?['need_permission'] as bool?) ?? false,
          error: res?['error'] as String?,
        );
      } catch (e) {
        return UpdateInstallResult(started: false, error: e.toString());
      }
    }

    if (Platform.isWindows) {
      try {
        final lower = filePath.toLowerCase();
        if (lower.endsWith('.zip')) {
          final exePath = Platform.resolvedExecutable;
          final appDir = File(exePath).parent.path;
          final scriptFile = File('${File(filePath).parent.path}\\apply_update.ps1');
          final safeZip = filePath.replaceAll("'", "''");
          final safeDir = appDir.replaceAll("'", "''");
          final safeExe = exePath.replaceAll("'", "''");
          await scriptFile.writeAsString(
            '''
\$ErrorActionPreference = "SilentlyContinue"
Wait-Process -Id $pid -Timeout 15
Expand-Archive -Path '$safeZip' -DestinationPath '$safeDir' -Force
Start-Process -FilePath '$safeExe'
''',
          );
          await Process.start(
            'powershell',
            ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-WindowStyle', 'Hidden', '-File', scriptFile.path],
            mode: ProcessStartMode.detached,
          );
        } else {
          await Process.start(filePath, const [], mode: ProcessStartMode.detached);
        }
        Future.delayed(const Duration(milliseconds: 300), () => exit(0));
        return const UpdateInstallResult(started: true);
      } catch (e) {
        return UpdateInstallResult(started: false, error: e.toString());
      }
    }

    if (Platform.isMacOS) {
      try {
        await Process.start('open', [filePath], mode: ProcessStartMode.detached);
        return const UpdateInstallResult(started: true);
      } catch (e) {
        return UpdateInstallResult(started: false, error: e.toString());
      }
    }

    return const UpdateInstallResult(started: false, error: '当前平台暂不支持自动安装');
  }
}
