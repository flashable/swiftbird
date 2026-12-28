import 'dart:async';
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

/// Cross-platform in-app updater with 4-way HTTP Range chunked downloads, resume,
/// 100ms progress throttling, system-proxy fallback, SHA-256 verification, and
/// seamless overwrite install on Windows and macOS.
class AppUpdater {
  static const _channel = MethodChannel('com.swiftbird.vpn/native');
  static const fallbackVersionName = '1.0.11';
  static const fallbackVersionCode = 111;
  static const _chunkConcurrency = 4;
  static const _minChunkedBytes = 2 * 1024 * 1024;
  static const _userAgent = 'SwiftBird-Updater/1.0';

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

  static http.Client _createClient({required bool useSystemProxy}) {
    if (!useSystemProxy) return createDirectHttpClient();
    return http.Client();
  }

  static Future<({bool supportsRange, int contentLength})> _probeRemote(
    Uri uri,
    bool useSystemProxy,
  ) async {
    final client = _createClient(useSystemProxy: useSystemProxy);
    try {
      final req = http.Request('HEAD', uri)..headers['User-Agent'] = _userAgent;
      final resp = await client.send(req).timeout(const Duration(seconds: 12));
      await resp.stream.drain<void>();
      if (resp.statusCode >= 200 && resp.statusCode < 300) {
        final accept = (resp.headers['accept-ranges'] ?? '').toLowerCase();
        final len = int.tryParse(resp.headers['content-length'] ?? '') ?? 0;
        return (supportsRange: accept.contains('bytes') && len >= _minChunkedBytes, contentLength: len);
      }
      return (supportsRange: false, contentLength: 0);
    } finally {
      client.close();
    }
  }

  static Future<void> _downloadChunk({
    required Uri uri,
    required File partFile,
    required int start,
    required int end,
    required bool useSystemProxy,
    required void Function(int delta) onDelta,
  }) async {
    final targetLen = end - start + 1;
    Object? lastErr;
    for (var attempt = 0; attempt < 3; attempt++) {
      var existing = 0;
      if (await partFile.exists()) {
        existing = await partFile.length();
        if (existing == targetLen) return;
        if (existing > targetLen) {
          await partFile.delete();
          existing = 0;
        }
      }
      final reqStart = start + existing;
      final client = _createClient(useSystemProxy: useSystemProxy || attempt == 2);
      IOSink? sink;
      try {
        final req = http.Request('GET', uri)
          ..headers['User-Agent'] = _userAgent
          ..headers['Range'] = 'bytes=$reqStart-$end';
        final resp = await client.send(req).timeout(const Duration(seconds: 20));
        if (resp.statusCode == 206) {
          sink = partFile.openWrite(mode: existing > 0 ? FileMode.append : FileMode.write);
        } else if (resp.statusCode == 200 && existing == 0) {
          // Server ignored Range header; fail fast so caller falls back to single stream.
          throw StateError('RANGE_NOT_SUPPORTED');
        } else {
          throw Exception('分片下载失败 (HTTP ${resp.statusCode})');
        }
        await for (final chunk in resp.stream.timeout(const Duration(seconds: 25))) {
          sink.add(chunk);
          onDelta(chunk.length);
        }
        await sink.flush();
        await sink.close();
        sink = null;
        if (await partFile.length() == targetLen) return;
      } on StateError {
        if (sink != null) {
          try {
            await sink.close();
          } catch (_) {}
        }
        rethrow;
      } catch (e) {
        lastErr = e;
        if (sink != null) {
          try {
            await sink.close();
          } catch (_) {}
        }
        await Future<void>.delayed(Duration(milliseconds: 350 * (attempt + 1)));
      } finally {
        client.close();
      }
    }
    throw lastErr ?? Exception('分片下载失败');
  }

  static Future<int> _downloadSingleStream({
    required Uri uri,
    required File file,
    required int expectedBytes,
    required bool useSystemProxy,
    required void Function(int received, int total) onThrottledProgress,
  }) async {
    final client = _createClient(useSystemProxy: useSystemProxy);
    IOSink? sink;
    try {
      final req = http.Request('GET', uri)..headers['User-Agent'] = _userAgent;
      final resp = await client.send(req).timeout(const Duration(seconds: 25));
      if (resp.statusCode < 200 || resp.statusCode >= 300) {
        throw Exception('下载失败 (HTTP ${resp.statusCode})');
      }
      final total = resp.contentLength ?? expectedBytes;
      var received = 0;
      sink = file.openWrite();
      await for (final chunk in resp.stream.timeout(const Duration(seconds: 30))) {
        sink.add(chunk);
        received += chunk.length;
        onThrottledProgress(received, total);
      }
      await sink.flush();
      await sink.close();
      sink = null;
      return received;
    } catch (_) {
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
    final uri = Uri.parse(url);

    // Throttle UI callbacks to <=10 Hz so high-throughput chunked reads never choke the UI thread.
    var lastEmitMs = 0;
    void emitDownloading(int received, int total, {bool force = false}) {
      final nowMs = DateTime.now().millisecondsSinceEpoch;
      if (!force && nowMs - lastEmitMs < 100) return;
      lastEmitMs = nowMs;
      onProgress(UpdateDownloadProgress(
        receivedBytes: received,
        totalBytes: total,
        stage: 'downloading',
      ));
    }

    var totalBytes = expectedBytes;
    var downloaded = false;

    // 1. Try 4-way HTTP Range download (direct first, fallback to system proxy on probe failure).
    for (final useProxy in const [false, true]) {
      try {
        final probe = await _probeRemote(uri, useProxy);
        if (!probe.supportsRange) break;
        totalBytes = probe.contentLength;

        final chunks = _chunkConcurrency;
        final chunkSize = (totalBytes + chunks - 1) ~/ chunks;
        final parts = <File>[];
        final receivedPerPart = List<int>.filled(chunks, 0);
        for (var i = 0; i < chunks; i++) {
          final part = File('$filePath.part$i');
          parts.add(part);
          final start = i * chunkSize;
          final end = (start + chunkSize - 1).clamp(0, totalBytes - 1);
          if (start <= end && await part.exists()) {
            final len = await part.length();
            final maxLen = end - start + 1;
            if (len <= maxLen) {
              receivedPerPart[i] = len;
            } else {
              await part.delete();
            }
          }
        }

        void emitSum({bool force = false}) {
          final sum = receivedPerPart.fold<int>(0, (a, b) => a + b);
          emitDownloading(sum, totalBytes, force: force);
        }

        emitSum(force: true);
        final futures = <Future<void>>[];
        for (var i = 0; i < chunks; i++) {
          final start = i * chunkSize;
          if (start >= totalBytes) continue;
          final end = (start + chunkSize - 1).clamp(0, totalBytes - 1);
          final idx = i;
          futures.add(_downloadChunk(
            uri: uri,
            partFile: parts[idx],
            start: start,
            end: end,
            useSystemProxy: useProxy,
            onDelta: (delta) {
              receivedPerPart[idx] += delta;
              emitSum();
            },
          ));
        }
        await Future.wait(futures);
        emitSum(force: true);

        if (await file.exists()) await file.delete();
        final out = file.openWrite();
        for (var i = 0; i < parts.length; i++) {
          if (i * chunkSize >= totalBytes) continue;
          await out.addStream(parts[i].openRead());
        }
        await out.flush();
        await out.close();
        for (final p in parts) {
          if (await p.exists()) {
            try {
              await p.delete();
            } catch (_) {}
          }
        }
        downloaded = true;
        break;
      } on StateError {
        break; // Server ignored Range header; fall back to single stream.
      } catch (_) {
        if (useProxy) break;
      }
    }

    // 2. Single-stream fallback (direct first, then system proxy).
    if (!downloaded) {
      if (await file.exists()) await file.delete();
      Object? lastErr;
      for (final useProxy in const [false, true]) {
        try {
          await _downloadSingleStream(
            uri: uri,
            file: file,
            expectedBytes: totalBytes,
            useSystemProxy: useProxy,
            onThrottledProgress: (r, t) {
              totalBytes = t > 0 ? t : totalBytes;
              emitDownloading(r, totalBytes);
            },
          );
          downloaded = true;
          break;
        } catch (e) {
          lastErr = e;
        }
      }
      if (!downloaded) {
        throw lastErr ?? Exception('下载失败，请稍后重试');
      }
    }

    final finalLen = await file.length();
    final cleanExpected = expectedSha256.trim().toLowerCase();
    if (cleanExpected.isNotEmpty) {
      onProgress(UpdateDownloadProgress(
        receivedBytes: finalLen,
        totalBytes: totalBytes > 0 ? totalBytes : finalLen,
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
      receivedBytes: finalLen,
      totalBytes: totalBytes > 0 ? totalBytes : finalLen,
      stage: 'ready',
    ));
    return filePath;
  }

  static String _shellQuotePosix(String s) => "'${s.replaceAll("'", "'\\''")}'";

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
        // Resolve the currently installed .app bundle path (e.g. /Applications/飞羽加速.app).
        final exeDir = File(Platform.resolvedExecutable).parent; // .../App.app/Contents/MacOS
        final appBundle = exeDir.parent.parent; // .../App.app
        final lowerApp = appBundle.path.toLowerCase();
        final canAutoReplace = lowerApp.endsWith('.app') &&
            (appBundle.path.startsWith('/Applications/') || appBundle.path.contains('/Applications/')) &&
            !appBundle.path.contains('/AppTranslocation/');

        if (!canAutoReplace) {
          await Process.start('open', [filePath], mode: ProcessStartMode.detached);
          return const UpdateInstallResult(started: true);
        }

        final scriptFile = File('${File(filePath).parent.path}/apply_macos_update.sh');
        final mntDir = '${File(filePath).parent.path}/sb_dmg_mnt';
        final safeDmg = _shellQuotePosix(filePath);
        final safeMnt = _shellQuotePosix(mntDir);
        final safeTarget = _shellQuotePosix(appBundle.path);
        final script = '''#!/bin/sh
DMG=$safeDmg
MNT=$safeMnt
TARGET=$safeTarget
APP_PID=$pid

# 1. Wait for current SwiftBird UI process to exit cleanly.
for i in \$(seq 1 40); do
  if ! kill -0 "\$APP_PID" 2>/dev/null; then
    break
  fi
  sleep 0.25
done

# 2. Stop any stale helper/core so overwrite never hits an unlinked cwd inode.
pkill -f swiftbird-core 2>/dev/null || true
pkill -f sing-box 2>/dev/null || true
sleep 0.5

# 3. Mount DMG silently, locate .app, overwrite cleanly via ditto, and relaunch.
mkdir -p "\$MNT"
if ! hdiutil attach "\$DMG" -nobrowse -readonly -mountpoint "\$MNT" >/dev/null 2>&1; then
  open "\$DMG"
  exit 1
fi
SRC_APP=\$(find "\$MNT" -maxdepth 1 -name "*.app" | head -n 1)
if [ -z "\$SRC_APP" ]; then
  hdiutil detach "\$MNT" -quiet >/dev/null 2>&1 || true
  open "\$DMG"
  exit 1
fi
STAGE_APP="\${TARGET}.updating"
rm -rf "\$STAGE_APP"
if ditto "\$SRC_APP" "\$STAGE_APP"; then
  xattr -dr com.apple.quarantine "\$STAGE_APP" 2>/dev/null || true
  rm -rf "\$TARGET"
  mv "\$STAGE_APP" "\$TARGET"
  hdiutil detach "\$MNT" -quiet >/dev/null 2>&1 || true
  rm -f "\$DMG" 2>/dev/null || true
  open -n "\$TARGET"
  exit 0
else
  rm -rf "\$STAGE_APP"
  hdiutil detach "\$MNT" -quiet >/dev/null 2>&1 || true
  open "\$DMG"
  exit 1
fi
''';
        await scriptFile.writeAsString(script);
        await Process.run('chmod', ['+x', scriptFile.path]);
        await Process.start('/bin/sh', [scriptFile.path], mode: ProcessStartMode.detached);
        Future.delayed(const Duration(milliseconds: 300), () => exit(0));
        return const UpdateInstallResult(started: true);
      } catch (e) {
        try {
          await Process.start('open', [filePath], mode: ProcessStartMode.detached);
          return const UpdateInstallResult(started: true);
        } catch (_) {
          return UpdateInstallResult(started: false, error: e.toString());
        }
      }
    }

    return const UpdateInstallResult(started: false, error: '当前平台暂不支持自动安装');
  }
}
