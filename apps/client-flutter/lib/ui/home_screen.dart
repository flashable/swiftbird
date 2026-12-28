import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../models/vpn_models.dart';
import '../services/api_client.dart';
import '../services/app_updater.dart';
import '../services/core_bridge_service.dart';
import 'brand_logo.dart';

enum TunnelState { disconnected, connecting, connected }

class HomeScreen extends StatefulWidget {
  final bool isDark;
  final VoidCallback onToggleTheme;

  const HomeScreen({
    super.key,
    required this.isDark,
    required this.onToggleTheme,
  });

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen>
    with SingleTickerProviderStateMixin, WidgetsBindingObserver {
  late SwiftBirdApiClient _api;
  final CoreBridgeService _core = CoreBridgeService();
  late final AnimationController _pulseCtrl;

  String _apiBaseUrl = 'http://43.131.56.208:8088';
  String _deviceUid = '';
  String _deviceName = '我的设备';
  String _platform = 'windows';

  UserProfile? _user;
  List<PublicNode> _nodes = [];
  List<PlanItem> _plans = [];
  List<AnnouncementItem> _announcements = [];
  List<OnlineSessionInfo> _onlineSessions = [];

  PublicNode? _selectedNode; // null => auto
  String _savedNodeUid = 'auto';
  String _routingMode = 'smart'; // smart | global
  String _proxyMode = 'system_proxy'; // system_proxy | tun
  bool _killSwitch = true;

  TunnelState _tunnelState = TunnelState.disconnected;
  String? _activeSessionId;
  PublicNode? _connectedNode;
  int _connectedSeconds = 0;
  double _downBytesPerSec = 0;
  double _upBytesPerSec = 0;
  int _lastTunRxBytes = 0;
  int _lastTunTxBytes = 0;
  bool _vpnSpeedSupported = false;
  final ValueNotifier<int> _liveStatsTick = ValueNotifier<int>(0);
  final Map<String, int?> _nodeLatencyMs = {};
  final Set<String> _probingNodeUids = {};
  bool _nodeRefreshInProgress = false;
  DateTime? _lastNodesRefreshAt;
  int? _activeTunnelRttMs;

  bool _initializing = true;
  bool _emailCodeEnabled = false;
  bool _passwordResetEnabled = false;
  bool _sessionKickHandling = false;
  String _appVersionName = AppUpdater.fallbackVersionName;
  int _appVersionCode = AppUpdater.fallbackVersionCode;
  String _appArch = '';
  String? _bannerError;
  int _versionTapCount = 0;
  bool _debugUnlocked = false;
  final List<String> _logs = [];

  Timer? _tickTimer;
  Timer? _heartbeatTimer;
  Timer? _healthProbeTimer;
  int _poorNetworkStrikes = 0;
  int _coreDownStrikes = 0;
  bool _autoSwitchInProgress = false;
  DateTime? _lastAutoSwitchAt;
  DateTime? _lastAutoRecoverAt;
  DateTime? _connectedAt;
  final Map<String, DateTime> _recentlyFailedNodes = {};

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _platform = _detectPlatform();
    _pulseCtrl = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1400),
    );
    _nativeChannel.setMethodCallHandler((call) async {
      if (call.method == 'onTrayExit') {
        if (_tunnelState == TunnelState.connected || _activeSessionId != null) {
          try {
            await _disconnect();
          } catch (_) {}
        }
        await _core.disposeDesktopCore();
        return true;
      }
      if (call.method == 'onNetworkPermissionGranted') {
        if (mounted && !_initializing && (_bannerError != null || _nodes.isEmpty)) {
          unawaited(_bootstrapApp());
        }
        return true;
      }
      return null;
    });
    _bootstrapApp();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed || _initializing) return;
    if (_user != null && _nodes.isEmpty) {
      _refreshCatalog().catchError((_) {});
    } else if (_bannerError != null) {
      _bootstrapApp();
    }
    if (_tunnelState == TunnelState.connected && _connectedNode != null) {
      unawaited(_verifyConnectedTunnelAfterResume());
    }
  }

  Future<void> _verifyConnectedTunnelAfterResume() async {
    final status = await _core.getTunnelRuntimeStatus();
    if (!mounted || _tunnelState != TunnelState.connected) return;
    if (status != null && !status.running) {
      await _recoverOrDisconnect(
        autoSwitch: _selectedNode == null,
        reason: status.lastError.isNotEmpty ? status.lastError : '连接已断开，请重试',
      );
      return;
    }
    // Keep manually selected nodes pinned even if a resume probe briefly fails.
    if (_selectedNode != null) return;
    final probe = await _probeActiveTunnel();
    if (!mounted || _tunnelState != TunnelState.connected) return;
    if (!probe.ok) {
      await _recoverOrDisconnect(
        autoSwitch: true,
        reason: '网络已切换或休眠超时，连接已断开',
      );
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _pulseCtrl.dispose();
    _liveStatsTick.dispose();
    _tickTimer?.cancel();
    _heartbeatTimer?.cancel();
    _healthProbeTimer?.cancel();
    super.dispose();
  }

  int _lastTitleBarKey = -1;

  void _syncDesktopTitleBar(bool isConnected) {
    if (!Platform.isWindows) return;
    final bgRgb = widget.isDark
        ? (isConnected ? 0x063247 : 0x10213A)
        : (isConnected ? 0xDDF7FF : 0xE7EFFB);
    final textRgb = widget.isDark ? 0xF1F5F9 : 0x0F172A;
    final key = (widget.isDark ? 1 : 0) | (bgRgb << 1);
    if (_lastTitleBarKey == key) return;
    _lastTitleBarKey = key;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _nativeChannel.invokeMethod('setTitleBarTheme', {
        'is_dark': widget.isDark,
        'bg_rgb': bgRgb,
        'text_rgb': textRgb,
      }).catchError((_) {});
    });
  }

  String _detectPlatform() {
    if (Platform.isWindows) return 'windows';
    if (Platform.isMacOS) return 'macos';
    if (Platform.isAndroid) return 'android';
    if (Platform.isIOS) return 'ios';
    return 'desktop';
  }

  bool get _isDesktop => Platform.isWindows || Platform.isMacOS || Platform.isLinux;

  void _log(String msg) {
    final now = DateTime.now();
    final ts =
        '${now.hour.toString().padLeft(2, '0')}:${now.minute.toString().padLeft(2, '0')}:${now.second.toString().padLeft(2, '0')}';
    _logs.insert(0, '[$ts] $msg');
    if (_logs.length > 60) _logs.removeLast();
  }

  Future<void> _bootstrapApp() async {
    setState(() {
      _initializing = true;
      _bannerError = null;
    });

    final prefs = await SharedPreferences.getInstance();
    final savedApi = prefs.getString('sb_api_base');
    if (savedApi == null ||
        savedApi.trim().isEmpty ||
        (savedApi.contains('127.0.0.1:8080') && !(prefs.getBool('sb_api_migrated_prod_8088') ?? false))) {
      _apiBaseUrl = 'http://43.131.56.208:8088';
      await prefs.setString('sb_api_base', _apiBaseUrl);
      await prefs.setBool('sb_api_migrated_prod_8088', true);
    } else {
      _apiBaseUrl = savedApi;
    }
    _deviceUid = prefs.getString('sb_device_uid') ?? _generateDeviceUid();
    _routingMode = prefs.getString('sb_routing_mode') ?? 'smart';
    _proxyMode = Platform.isIOS ? 'tun' : (prefs.getString('sb_proxy_mode') ?? 'system_proxy');
    _savedNodeUid = prefs.getString('sb_selected_node') ?? 'auto';
    _killSwitch = prefs.getBool('sb_kill_switch') ?? true;
    await prefs.setString('sb_device_uid', _deviceUid);

    _deviceName = await _core.getFriendlyDeviceName();
    final appInfo = await AppUpdater.getAppInfo();
    _appVersionName = appInfo.versionName;
    _appVersionCode = appInfo.versionCode;
    _appArch = appInfo.arch;

    final savedToken = prefs.getString('sb_jwt_token');
    _api = SwiftBirdApiClient(endpoints: [_apiBaseUrl], token: savedToken);
    _api.onSessionKicked = _handleSessionKicked;

    try {
      await _api.bootstrap();
      _emailCodeEnabled = _api.emailCodeEnabled;
      _passwordResetEnabled = _api.passwordResetEnabled;
      _announcements = _api.announcements;
      _log('服务已连接');

      try {
        final mf = await _api.fetchFailoverManifest();
        final ok = await _core.verifyFailoverManifest(
          manifestRaw: (mf['manifest_raw'] as String?) ?? '',
          signatureB64: (mf['signature'] as String?) ?? '',
          signingPubKeyB64: _api.signingPubKey ?? ((mf['signing_pub_key'] as String?) ?? ''),
        );
        if (ok) {
          final eps = ((mf['manifest'] as Map<String, dynamic>)['endpoints'] as List<dynamic>? ?? const [])
              .map((e) => e.toString())
              .where((e) => e.isNotEmpty && !e.contains('.example'))
              .toList();
          if (eps.isNotEmpty) {
            _api.endpoints = <String>{_apiBaseUrl, ...eps}.toList();
          }
        }
      } catch (_) {}

      final loggedOut = prefs.getBool('sb_logged_out') ?? false;
      if (savedToken != null && savedToken.isNotEmpty) {
        try {
          final me = await _api.getMe();
          _user = me.user;
          _onlineSessions = me.onlineSessions;
          await _refreshCatalog();
        } catch (_) {
          await prefs.remove('sb_jwt_token');
          _api.token = null;
          if (!loggedOut) {
            await _loginAsGuest(prefs);
            await _refreshCatalog();
          } else {
            _user = null;
            _onlineSessions = [];
            _nodes = [];
          }
        }
      } else if (!loggedOut) {
        await _loginAsGuest(prefs);
        await _refreshCatalog();
      } else {
        _user = null;
        _onlineSessions = [];
        _nodes = [];
      }

      // Sync UI with real native VPN state if the service is already running
      if (await _core.isNativeVpnRunning() && mounted) {
        setState(() => _tunnelState = TunnelState.connected);
        _startTimers(60);
      }
    } catch (e) {
      _bannerError = '网络暂时不可用，请稍后重试';
      final detail = (e is ApiException && e.debugDetail != null && e.debugDetail!.isNotEmpty)
          ? '$e [${e.debugDetail}]'
          : '$e';
      _log('初始化失败：$detail');
    } finally {
      if (mounted) {
        setState(() => _initializing = false);
        _maybeShowPopupAnnouncement();
        _checkAndPromptUpdate(silent: true);
      }
    }
  }

  Future<void> _loginAsGuest(SharedPreferences prefs) async {
    final res = await _api.guestAuth(
      deviceUid: _deviceUid,
      platform: _platform,
      deviceName: _deviceName,
    );
    await prefs.setString('sb_jwt_token', res.token);
    await prefs.setBool('sb_logged_out', false);
    _user = res.user;
    _log(res.isNew ? '已开启新设备试用' : '已恢复登录');
  }

  Future<void> _refreshCatalog() async {
    final results = await Future.wait([
      _api.listNodes(),
      _api.listPlans(),
      _api.getMe(),
      _api.listAnnouncements().catchError((_) => _announcements),
    ]);
    if (!mounted) return;
    final fetchedNodes = results[0] as List<PublicNode>;
    PublicNode? matched;
    if (_savedNodeUid != 'auto') {
      for (final n in fetchedNodes) {
        if (n.nodeUid == _savedNodeUid) {
          matched = n;
          break;
        }
      }
    }
    setState(() {
      _nodes = fetchedNodes;
      _selectedNode = matched;
      _plans = results[1] as List<PlanItem>;
      final me = results[2] as ({UserProfile user, List<OnlineSessionInfo> onlineSessions});
      _user = me.user;
      _onlineSessions = me.onlineSessions;
      _announcements = results[3] as List<AnnouncementItem>;
    });
  }

  Future<void> _switchRoutingMode(String nextMode) async {
    if (_routingMode == nextMode) return;
    HapticFeedback.selectionClick();
    setState(() => _routingMode = nextMode);
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString('sb_routing_mode', nextMode);

    if (_tunnelState == TunnelState.connected) {
      _showSnack('正在切换至${nextMode == 'smart' ? '智能分流' : '全局模式'}...');
      await _connect(silentSnack: '已切换至${nextMode == 'smart' ? '智能分流' : '全局模式'}');
    }
  }

  Future<void> _selectNode(PublicNode? node) async {
    HapticFeedback.selectionClick();
    final nextUid = node?.nodeUid ?? 'auto';
    final changed = _selectedNode?.nodeUid != node?.nodeUid;
    setState(() {
      _selectedNode = node;
      _savedNodeUid = nextUid;
    });
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString('sb_selected_node', nextUid);

    if (changed && _tunnelState == TunnelState.connected) {
      await _connect(silentSnack: '已切换至 ${node?.name ?? '自动选择'}');
    }
  }

  Future<void> _toggleConnection() async {
    if (_tunnelState == TunnelState.connecting) return;
    HapticFeedback.mediumImpact();
    if (_tunnelState == TunnelState.connected) {
      await _disconnect();
      return;
    }

    if (_user == null) {
      _showSnack('请先登录或注册账号');
      _showAccountSheet();
      return;
    }

    final sub = _user?.subscription;
    if (sub != null && !sub.isActive) {
      final msg = sub.isTrafficExhausted
          ? '体验流量已用完，开通套餐即可继续使用'
          : '当前时长已到期，续费后即可继续连接';
      _showSnack(msg);
      _showMembershipSheet();
      return;
    }

    await _connect();
  }

  Future<void> _connect({String? silentSnack, String? nodeUidOverride}) async {
    setState(() {
      _tunnelState = TunnelState.connecting;
      _bannerError = null;
    });
    _pulseCtrl.repeat(reverse: true);

    try {
      String targetNodeUid = nodeUidOverride ?? _selectedNode?.nodeUid ?? 'auto';
      // In Auto mode, measure real client-side RTT + jitter instead of letting the control plane guess blindly.
      if (targetNodeUid == 'auto') {
        final bestNode = await _pickBestFallbackNode('');
        if (bestNode != null) {
          targetNodeUid = bestNode.nodeUid;
          _log('自动选定节点：${bestNode.name}');
        }
      }

      final kp = await _core.generateKeyPair();
      final pubB64 = await _core.exportPubKeyB64(kp);

      final acquired = await _api.acquireConnection(
        nodeUid: targetNodeUid,
        sceneTag: 'smart',
        routingMode: _routingMode,
        proxyMode: Platform.isIOS ? 'tun' : _proxyMode,
        deviceUid: _deviceUid,
        deviceName: _deviceName,
        platform: _platform,
        clientEphemeralPub: pubB64,
      );

      final report = await _core.startTunnel(
        acquired: acquired,
        clientKeyPair: kp,
        expectedSigningPubKey: _api.signingPubKey,
      );

      _activeSessionId = acquired.sessionId;
      _connectedNode = acquired.node;
      _connectedSeconds = 0;
      _connectedAt = DateTime.now();
      _poorNetworkStrikes = 0;

      _log('已连接：${acquired.node.name} (${report.engineMode})');
      _startTimers(acquired.heartbeatIntervalS);

      _pulseCtrl.stop();
      setState(() => _tunnelState = TunnelState.connected);
      if (silentSnack != null) _showSnack(silentSnack);
      try {
        await _refreshCatalog();
      } catch (e) {
        _log('连接后刷新状态略过：$e');
      }
    } on DeviceLimitConflictException catch (conflict) {
      _pulseCtrl.stop();
      setState(() => _tunnelState = TunnelState.disconnected);
      if (mounted) {
        _showDeviceLimitDialog(conflict);
      }
    } catch (e) {
      _pulseCtrl.stop();
      _log('连接失败：$e');
      final raw = e.toString();
      setState(() {
        _tunnelState = TunnelState.disconnected;
        _bannerError = _friendlyError(e);
      });
      if (raw.contains('过期') || raw.contains('流量')) {
        _showMembershipSheet();
      }
    }
  }

  Future<void> _handleSessionKicked(String msg) async {
    if (_sessionKickHandling || !mounted) return;
    _sessionKickHandling = true;
    try {
      _pulseCtrl.stop();
      _tickTimer?.cancel();
      _heartbeatTimer?.cancel();
      _healthProbeTimer?.cancel();
      await _core.stopTunnel();
      final prefs = await SharedPreferences.getInstance();
      await prefs.remove('sb_jwt_token');
      await prefs.setBool('sb_logged_out', true);
      _api.token = null;
      if (mounted) {
        setState(() {
          _tunnelState = TunnelState.disconnected;
          _activeSessionId = null;
          _connectedNode = null;
          _connectedSeconds = 0;
          _downBytesPerSec = 0;
          _upBytesPerSec = 0;
          _lastTunRxBytes = 0;
          _lastTunTxBytes = 0;
          _vpnSpeedSupported = false;
          _user = null;
          _onlineSessions = [];
          _nodes = [];
          _selectedNode = null;
          _nodeLatencyMs.clear();
          _probingNodeUids.clear();
          _lastNodesRefreshAt = null;
          _activeTunnelRttMs = null;
        });
        _liveStatsTick.value++;
        _showSnack(msg.isNotEmpty ? msg : '该账号已在其他设备登录，当前设备已下线');
        _showAccountSheet();
      }
    } finally {
      _sessionKickHandling = false;
    }
  }

  Future<void> _disconnect() async {
    _pulseCtrl.stop();
    _tickTimer?.cancel();
    _heartbeatTimer?.cancel();
    _healthProbeTimer?.cancel();
    _poorNetworkStrikes = 0;
    await _core.stopTunnel();
    try {
      await _api.disconnect(_deviceUid);
    } catch (_) {}
    _log('已断开');
    if (mounted) {
      setState(() {
        _tunnelState = TunnelState.disconnected;
        _activeSessionId = null;
        _connectedNode = null;
        _connectedSeconds = 0;
        _downBytesPerSec = 0;
        _upBytesPerSec = 0;
        _lastTunRxBytes = 0;
        _lastTunTxBytes = 0;
        _vpnSpeedSupported = false;
        _activeTunnelRttMs = null;
      });
      _liveStatsTick.value++;
    }
    try {
      await _refreshCatalog();
    } catch (_) {}
  }

  void _startTimers(int heartbeatSec) {
    _tickTimer?.cancel();
    _heartbeatTimer?.cancel();
    _healthProbeTimer?.cancel();
    _lastTunRxBytes = 0;
    _lastTunTxBytes = 0;
    _downBytesPerSec = 0;
    _upBytesPerSec = 0;
    _vpnSpeedSupported = false;
    _poorNetworkStrikes = 0;
    _coreDownStrikes = 0;
    _liveStatsTick.value++;

    // Monitor BOTH Auto and Manual modes so the UI never stays stuck on "connected" after a node drops.
    _healthProbeTimer = Timer.periodic(const Duration(seconds: 15), (_) {
      _checkAutoNodeHealth();
    });

    var tickCount = 0;
    _tickTimer = Timer.periodic(const Duration(seconds: 1), (_) async {
      if (!mounted || _tunnelState != TunnelState.connected) return;
      tickCount++;
      if (tickCount % 3 == 0 && !_autoSwitchInProgress) {
        final runtime = await _core.getTunnelRuntimeStatus();
        if (!mounted || _tunnelState != TunnelState.connected) return;
        if (runtime != null && !runtime.running) {
          _coreDownStrikes++;
          if (_coreDownStrikes >= 2) {
            _coreDownStrikes = 0;
            final reason = runtime.lastError.trim().isNotEmpty ? runtime.lastError.trim() : '连接已断开';
            await _recoverOrDisconnect(autoSwitch: _selectedNode == null, reason: reason);
            return;
          }
        } else if (runtime != null && runtime.running) {
          _coreDownStrikes = 0;
        }
      }
      final stats = await _core.getVpnStats();
      if (!mounted || _tunnelState != TunnelState.connected) return;
      if (!stats.supported) {
        setState(() {
          _connectedSeconds++;
          _vpnSpeedSupported = false;
        });
        _liveStatsTick.value++;
        return;
      }
      final rxDelta = _lastTunRxBytes > 0 && stats.rxBytes >= _lastTunRxBytes
          ? (stats.rxBytes - _lastTunRxBytes).toDouble()
          : 0.0;
      final txDelta = _lastTunTxBytes > 0 && stats.txBytes >= _lastTunTxBytes
          ? (stats.txBytes - _lastTunTxBytes).toDouble()
          : 0.0;
      _lastTunRxBytes = stats.rxBytes;
      _lastTunTxBytes = stats.txBytes;
      setState(() {
        _connectedSeconds++;
        _vpnSpeedSupported = true;
        _downBytesPerSec = rxDelta;
        _upBytesPerSec = txDelta;
      });
      _liveStatsTick.value++;
    });

    _heartbeatTimer = Timer.periodic(Duration(seconds: max(15, heartbeatSec ~/ 2)), (_) async {
      if (_activeSessionId == null) return;
      try {
        final alive = await _api.heartbeat(
          deviceUid: _deviceUid,
          sessionId: _activeSessionId!,
        );
        if (!alive && mounted) {
          // Verify whether the account was truly kicked or only the VPN session TTL expired / server restarted.
          try {
            final me = await _api.getMe();
            if (!mounted) return;
            setState(() {
              _user = me.user;
              _onlineSessions = me.onlineSessions;
            });
            _log('连接已失效，正在重连...');
            await _recoverOrDisconnect(
              autoSwitch: _selectedNode == null,
              reason: '连接已失效，请重新连接',
            );
          } on SessionKickedException catch (e) {
            await _handleSessionKicked(e.message);
          } catch (_) {
            // Keep UI honest only after health probe confirms tunnel is unusable.
          }
          return;
        }
        // Periodically refresh real subscription quota usage so remaining GB updates live
        final me = await _api.getMe();
        if (!mounted) return;
        setState(() {
          _user = me.user;
          _onlineSessions = me.onlineSessions;
        });
        final latestSub = me.user.subscription;
        if (latestSub != null && latestSub.isTrafficExhausted) {
          _showSnack('体验流量已用完，开通套餐即可继续使用');
          await _disconnect();
          if (mounted) _showMembershipSheet();
        }
      } on SessionKickedException catch (e) {
        await _handleSessionKicked(e.message);
      } catch (_) {}
    });
  }

  Future<({bool ok, int latencyMs})> _probeActiveTunnel() async {
    final client = HttpClient();
    client.findProxy = (_) => 'PROXY 127.0.0.1:17890';
    client.connectionTimeout = const Duration(seconds: 4);
    final sw = Stopwatch()..start();
    try {
      final req = await client
          .getUrl(Uri.parse('https://www.gstatic.com/generate_204'))
          .timeout(const Duration(seconds: 4));
      final resp = await req.close().timeout(const Duration(seconds: 4));
      await resp.drain<void>();
      sw.stop();
      final ok = resp.statusCode == 204 || resp.statusCode == 200;
      return (ok: ok, latencyMs: sw.elapsedMilliseconds);
    } catch (_) {
      sw.stop();
      return (ok: false, latencyMs: sw.elapsedMilliseconds);
    } finally {
      client.close(force: true);
    }
  }

  Future<int?> _tcpProbeOnceMs(String host, int port) async {
    final sw = Stopwatch()..start();
    Socket? socket;
    try {
      socket = await Socket.connect(
        host,
        port,
        timeout: const Duration(milliseconds: 1200),
      );
      sw.stop();
      return sw.elapsedMilliseconds;
    } catch (_) {
      return null;
    } finally {
      socket?.destroy();
    }
  }

  // Run 3 fast TCP probes and score median RTT + jitter penalty to catch 1s SYN retransmits.
  Future<int?> _tcpProbeNodeMs(PublicNode node) async {
    final host = node.probeHost.trim();
    if (host.isEmpty || node.probePort <= 0) return null;
    final samples = <int>[];
    final s1 = await _tcpProbeOnceMs(host, node.probePort);
    if (s1 != null) samples.add(s1);
    await Future<void>.delayed(const Duration(milliseconds: 30));
    final s2 = await _tcpProbeOnceMs(host, node.probePort);
    if (s2 != null) samples.add(s2);
    await Future<void>.delayed(const Duration(milliseconds: 30));
    final s3 = await _tcpProbeOnceMs(host, node.probePort);
    if (s3 != null) samples.add(s3);
    if (samples.isEmpty) return null;
    samples.sort();
    final median = samples[samples.length ~/ 2];
    final spikes = samples.where((ms) => ms >= 900).length;
    final missing = 3 - samples.length;
    // Penalize packet-loss retransmits / timeouts heavily so Auto mode avoids unstable paths.
    return median + spikes * 180 + missing * 250;
  }

  Future<PublicNode?> _pickBestFallbackNode(String currentUid) async {
    try {
      final latest = await _api.listNodes();
      if (mounted && latest.isNotEmpty) {
        _nodes = latest;
      }
    } catch (_) {}

    final now = DateTime.now();
    _recentlyFailedNodes.removeWhere((_, at) => now.difference(at) > const Duration(minutes: 5));

    var candidates = _nodes
        .where((n) =>
            (n.status == 'online' || n.status == 'degraded') &&
            n.nodeUid != currentUid &&
            !_recentlyFailedNodes.containsKey(n.nodeUid))
        .toList();
    if (candidates.isEmpty) {
      candidates = _nodes
          .where((n) => (n.status == 'online' || n.status == 'degraded') && n.nodeUid != currentUid)
          .toList();
    }
    if (candidates.isEmpty) return null;

    final probed = await Future.wait(
      candidates.map((n) async => (node: n, rtt: await _tcpProbeNodeMs(n))),
    );
    final reachable = probed.where((p) => p.rtt != null).toList();
    if (reachable.isNotEmpty) {
      reachable.sort((a, b) {
        final cmp = a.rtt!.compareTo(b.rtt!);
        if (cmp != 0) return cmp;
        return b.node.healthScore.compareTo(a.node.healthScore);
      });
      return reachable.first.node;
    }

    candidates.sort((a, b) {
      if (a.healthScore != b.healthScore) return b.healthScore.compareTo(a.healthScore);
      return a.loadPercent.compareTo(b.loadPercent);
    });
    return candidates.first;
  }

  Future<void> _recoverOrDisconnect({required bool autoSwitch, required String reason}) async {
    if (!mounted || _autoSwitchInProgress || _tunnelState != TunnelState.connected) return;
    _autoSwitchInProgress = true;
    try {
      final now = DateTime.now();
      final canAutoRecover = _lastAutoRecoverAt == null ||
          now.difference(_lastAutoRecoverAt!) >= const Duration(seconds: 90);
      if (canAutoRecover && (_selectedNode != null || _connectedNode != null)) {
        _lastAutoRecoverAt = now;
        _poorNetworkStrikes = 0;
        _coreDownStrikes = 0;
        final manualUid = _selectedNode?.nodeUid;
        final targetUid = (manualUid != null && manualUid.isNotEmpty)
            ? manualUid
            : (autoSwitch
                ? ((await _pickBestFallbackNode(_connectedNode!.nodeUid))?.nodeUid ?? _connectedNode!.nodeUid)
                : _connectedNode!.nodeUid);
        _log('连接中断，重连：$targetUid');
        await _connect(
          nodeUidOverride: targetUid,
          silentSnack: '连接已恢复',
        );
        if (mounted && _tunnelState == TunnelState.connected) {
          return;
        }
      }
      _log('连接已断开：$reason');
      await _disconnect();
      if (mounted) {
        _showSnack(reason);
      }
    } catch (_) {
      await _disconnect();
      if (mounted) {
        _showSnack(reason);
      }
    } finally {
      _autoSwitchInProgress = false;
    }
  }

  Future<void> _checkAutoNodeHealth() async {
    if (!mounted ||
        _autoSwitchInProgress ||
        _tunnelState != TunnelState.connected ||
        _connectedNode == null) {
      return;
    }
    final now = DateTime.now();
    // Skip right after connecting so node-agent finishes 3s credential sync cleanly.
    if (_connectedAt != null && now.difference(_connectedAt!) < const Duration(seconds: 12)) {
      return;
    }

    final isAutoMode = _selectedNode == null;
    final probe = await _probeActiveTunnel();
    if (!mounted || _tunnelState != TunnelState.connected) return;

    // When the user manually selected a node, keep it pinned and only refresh RTT display.
    if (!isAutoMode) {
      if (probe.ok) {
        _poorNetworkStrikes = 0;
        _activeTunnelRttMs = probe.latencyMs;
        _liveStatsTick.value++;
      }
      return;
    }

    // In Auto mode, tolerate transient RTT spikes and only switch when the tunnel fails repeatedly.
    const severeRttThresholdMs = 2500;
    final isHealthy = probe.ok && probe.latencyMs < severeRttThresholdMs;
    if (isHealthy) {
      _poorNetworkStrikes = 0;
      _activeTunnelRttMs = probe.latencyMs;
      _liveStatsTick.value++;
      return;
    }

    _poorNetworkStrikes++;
    _log('连通性探测失败 ($_poorNetworkStrikes/3)：ok=${probe.ok} ${probe.latencyMs}ms');
    if (_poorNetworkStrikes < 3) return;

    // Cooldown prevents flapping back and forth in Auto mode.
    if (_lastAutoSwitchAt != null && now.difference(_lastAutoSwitchAt!) < const Duration(seconds: 60)) {
      if (!probe.ok) {
        _poorNetworkStrikes = 0;
        await _recoverOrDisconnect(autoSwitch: false, reason: '当前节点已断开，请重试');
      }
      return;
    }

    _autoSwitchInProgress = true;
    try {
      final failedUid = _connectedNode!.nodeUid;
      final failedName = _connectedNode!.name;
      _recentlyFailedNodes[failedUid] = DateTime.now();
      final nextNode = await _pickBestFallbackNode(failedUid);
      if (nextNode == null || !mounted || _tunnelState != TunnelState.connected || _selectedNode != null) {
        if (!probe.ok && mounted) {
          _poorNetworkStrikes = 0;
          await _disconnect();
          _showSnack('连接已断开，暂无其他可用节点');
        }
        return;
      }
      _lastAutoSwitchAt = DateTime.now();
      _poorNetworkStrikes = 0;
      _log('自动切换：$failedName -> ${nextNode.name}');
      await _connect(
        nodeUidOverride: nextNode.nodeUid,
        silentSnack: '已切换至 ${nextNode.name}',
      );
    } finally {
      _autoSwitchInProgress = false;
    }
  }

  String _generateDeviceUid() {
    final rng = Random.secure();
    final bytes = List<int>.generate(8, (_) => rng.nextInt(256));
    final hex = bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join();
    return '${_platform}_$hex';
  }

  String _friendlyError(Object e) {
    final raw = e.toString().replaceFirst('Exception: ', '').trim();
    if (raw.isEmpty ||
        raw.contains('Socket') ||
        raw.contains('ClientException') ||
        raw.contains('Timeout') ||
        raw.contains('Handshake') ||
        raw.contains('FormatException') ||
        raw.contains('http://') ||
        raw.contains('https://')) {
      return '网络连接失败，请稍后重试';
    }
    return raw;
  }

  String _formatDuration(int sec) {
    final h = (sec ~/ 3600).toString().padLeft(2, '0');
    final m = ((sec % 3600) ~/ 60).toString().padLeft(2, '0');
    final s = (sec % 60).toString().padLeft(2, '0');
    return '$h:$m:$s';
  }

  String _formatRemaining(SubscriptionInfo? sub) {
    if (sub == null) return '未开通';
    if (sub.isTrialTrafficMode) {
      if (sub.isTrafficExhausted) return '体验流量已用完';
      return '剩余 ${_formatGB(sub.remainingTrafficBytes)} 体验流量';
    }
    if (sub.isTrafficExhausted) return '流量已用完';
    final diff = sub.expireAt.difference(DateTime.now().toUtc());
    if (diff.isNegative) return '已到期';
    if (diff.inDays >= 1) return '剩余 ${diff.inDays} 天';
    final hours = max(1, diff.inHours);
    return '剩余 $hours 小时';
  }

  String _formatSpeed(double bytesPerSec) {
    if (bytesPerSec < 1024) return '${bytesPerSec.round()} B/s';
    if (bytesPerSec < 1024 * 1024) return '${(bytesPerSec / 1024).toStringAsFixed(1)} KB/s';
    return '${(bytesPerSec / (1024 * 1024)).toStringAsFixed(2)} MB/s';
  }

  String _formatBytesSmart(int bytes) {
    if (bytes < 1024) return '$bytes B';
    if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(1)} KB';
    if (bytes < 1024 * 1024 * 1024) return '${(bytes / (1024 * 1024)).toStringAsFixed(2)} MB';
    return '${(bytes / (1024 * 1024 * 1024)).toStringAsFixed(2)} GB';
  }

  String _formatGB(int bytes) {
    final gb = bytes / (1024 * 1024 * 1024);
    return '${gb.toStringAsFixed(gb >= 10 ? 1 : 2)} GB';
  }

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    final cardBg = widget.isDark ? const Color(0xFF131D30) : Colors.white;
    final borderCol = widget.isDark ? const Color(0xFF22324D) : const Color(0xFFDDE5F0);

    final isConnected = _tunnelState == TunnelState.connected;
    final isConnecting = _tunnelState == TunnelState.connecting;
    _syncDesktopTitleBar(isConnected);
    final sub = _user?.subscription;

    final overlayStyle = SystemUiOverlayStyle(
      statusBarColor: Colors.transparent,
      statusBarIconBrightness: widget.isDark ? Brightness.light : Brightness.dark,
      statusBarBrightness: widget.isDark ? Brightness.dark : Brightness.light,
      systemNavigationBarColor: Colors.transparent,
      systemNavigationBarIconBrightness: widget.isDark ? Brightness.light : Brightness.dark,
      systemNavigationBarContrastEnforced: false,
    );

    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: overlayStyle,
      child: Scaffold(
        extendBody: true,
        extendBodyBehindAppBar: true,
        body: Container(
          decoration: BoxDecoration(
            gradient: RadialGradient(
              center: const Alignment(0, -0.85),
              radius: 1.15,
              colors: widget.isDark
                  ? [
                      (isConnected ? const Color(0xFF063247) : const Color(0xFF10213A)),
                      const Color(0xFF090F1A),
                    ]
                  : [
                      (isConnected ? const Color(0xFFDDF7FF) : const Color(0xFFE7EFFB)),
                      const Color(0xFFF3F6FB),
                    ],
            ),
          ),
          child: SafeArea(
            child: Center(
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 420),
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 14),
                  child: Column(
                    children: [
                      // Minimal Top Bar
                      Row(
                        children: [
                          const SwiftBirdLogo(size: 36, borderRadius: 10),
                          const SizedBox(width: 10),
                          Expanded(
                            child: GestureDetector(
                              behavior: HitTestBehavior.opaque,
                              onTap: _showAccountSheet,
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Row(
                                    children: [
                                      const Text(
                                        '飞羽加速',
                                        style: TextStyle(fontSize: 16, fontWeight: FontWeight.w700),
                                      ),
                                      if (_user != null) ...[
                                        const SizedBox(width: 7),
                                        Flexible(
                                          child: _buildHeaderMemberBadge(ctx: context, sub: sub),
                                        ),
                                      ],
                                    ],
                                  ),
                                  Text(
                                    _user == null
                                        ? '点击登录'
                                        : (_user!.isGuest ? '试用账号 · 点此登录/绑定' : _user!.email!),
                                    overflow: TextOverflow.ellipsis,
                                    style: TextStyle(
                                      fontSize: 11.5,
                                      color: cs.onSurface.withValues(alpha: 0.62),
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          ),
                          IconButton(
                            tooltip: '更多',
                            onPressed: _showMoreSheet,
                            icon: const Icon(Icons.more_horiz_rounded, size: 24),
                          ),
                        ],
                      ),

                      if (_announcements.isNotEmpty)
                        GestureDetector(
                          onTap: _showAnnouncementsSheet,
                          child: Container(
                            margin: const EdgeInsets.only(top: 10),
                            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                            decoration: BoxDecoration(
                              color: cs.primary.withValues(alpha: widget.isDark ? 0.1 : 0.12),
                              borderRadius: BorderRadius.circular(10),
                              border: Border.all(
                                color: cs.primary.withValues(alpha: 0.28),
                              ),
                            ),
                            child: Row(
                              children: [
                                Icon(Icons.campaign_rounded, color: cs.primary, size: 17),
                                const SizedBox(width: 8),
                                Expanded(
                                  child: Text(
                                    _announcements.first.title,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w500),
                                  ),
                                ),
                                const Icon(Icons.chevron_right_rounded, size: 17, color: Colors.grey),
                              ],
                            ),
                          ),
                        ),

                      if (_bannerError != null)
                        Container(
                          margin: const EdgeInsets.only(top: 10),
                          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                          decoration: BoxDecoration(
                            color: Colors.red.withValues(alpha: 0.14),
                            borderRadius: BorderRadius.circular(10),
                          ),
                          child: Row(
                            children: [
                              const Icon(Icons.info_outline, color: Colors.redAccent, size: 16),
                              const SizedBox(width: 8),
                              Expanded(
                                child: Text(_bannerError!, style: const TextStyle(fontSize: 12)),
                              ),
                              TextButton(
                                onPressed: _bootstrapApp,
                                style: TextButton.styleFrom(
                                  padding: const EdgeInsets.symmetric(horizontal: 8),
                                  minimumSize: Size.zero,
                                  tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                                ),
                                child: const Text('重试', style: TextStyle(fontSize: 12)),
                              ),
                            ],
                          ),
                        ),

                      const Spacer(),

                      // Center One-Tap Connect Button with Pulse Glow
                      AnimatedBuilder(
                        animation: _pulseCtrl,
                        builder: (context, child) {
                          final scale = isConnecting ? 1.0 + _pulseCtrl.value * 0.04 : 1.0;
                          return Transform.scale(scale: scale, child: child);
                        },
                        child: GestureDetector(
                          onTap: _initializing ? null : _toggleConnection,
                          child: AnimatedContainer(
                            duration: const Duration(milliseconds: 260),
                            width: 176,
                            height: 176,
                            decoration: BoxDecoration(
                              shape: BoxShape.circle,
                              gradient: LinearGradient(
                                begin: Alignment.topLeft,
                                end: Alignment.bottomRight,
                                colors: isConnected
                                    ? const [Color(0xFF00D1FF), Color(0xFF10B981)]
                                    : isConnecting
                                        ? const [Color(0xFFF59E0B), Color(0xFF2563EB)]
                                        : [cardBg, cardBg],
                              ),
                              border: Border.all(
                                color: isConnected ? const Color(0xFF00D1FF) : borderCol,
                                width: isConnected ? 3 : 2,
                              ),
                              boxShadow: [
                                BoxShadow(
                                  color: (isConnected ? const Color(0xFF00D1FF) : Colors.black)
                                      .withValues(alpha: isConnected ? 0.34 : 0.16),
                                  blurRadius: isConnected ? 36 : 20,
                                ),
                              ],
                            ),
                            child: Column(
                              mainAxisAlignment: MainAxisAlignment.center,
                              children: [
                                if (isConnecting || _initializing)
                                  const SizedBox(
                                    width: 34,
                                    height: 34,
                                    child: CircularProgressIndicator(strokeWidth: 3, color: Colors.white),
                                  )
                                else
                                  Icon(
                                    Icons.power_settings_new_rounded,
                                    size: 50,
                                    color: isConnected ? Colors.white : cs.primary,
                                  ),
                                const SizedBox(height: 10),
                                Text(
                                  _initializing
                                      ? '加载中'
                                      : isConnected
                                          ? '已连接'
                                          : isConnecting
                                              ? '连接中...'
                                              : '点击连接',
                                  style: TextStyle(
                                    fontSize: 16,
                                    fontWeight: FontWeight.w700,
                                    color: (isConnected || isConnecting) ? Colors.white : cs.onSurface,
                                  ),
                                ),
                                if (isConnected)
                                  Padding(
                                    padding: const EdgeInsets.only(top: 2),
                                    child: Text(
                                      _formatDuration(_connectedSeconds),
                                      style: const TextStyle(fontSize: 12, color: Colors.white70),
                                    ),
                                  ),
                              ],
                            ),
                          ),
                        ),
                      ),

                      const SizedBox(height: 16),

                      if (isConnected)
                        if (_isDesktop && !_vpnSpeedSupported)
                          _metricChip(
                            Icons.verified_user_rounded,
                            _connectedNode != null ? '已连接 · ${_connectedNode!.name}' : '已连接',
                            const Color(0xFF10B981),
                          )
                        else
                          Row(
                            mainAxisAlignment: MainAxisAlignment.center,
                            children: [
                              _metricChip(Icons.arrow_downward_rounded, _formatSpeed(_downBytesPerSec), const Color(0xFF10B981)),
                              const SizedBox(width: 12),
                              _metricChip(Icons.arrow_upward_rounded, _formatSpeed(_upBytesPerSec), const Color(0xFF00D1FF)),
                            ],
                          )
                      else
                        Text(
                          '未连接',
                          style: TextStyle(fontSize: 13, color: cs.onSurface.withValues(alpha: 0.48)),
                        ),

                      const Spacer(),

                      // Sleek Home Mode Switcher: 智能分流 / 全局模式
                      Container(
                        padding: const EdgeInsets.all(4),
                        decoration: BoxDecoration(
                          color: cardBg.withValues(alpha: widget.isDark ? 0.88 : 0.95),
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(color: borderCol),
                        ),
                        child: Row(
                          children: [
                            _modeSegment(
                              label: '智能分流',
                              hint: '国内直连',
                              selected: _routingMode == 'smart',
                              onTap: () => _switchRoutingMode('smart'),
                            ),
                            _modeSegment(
                              label: '全局模式',
                              hint: '全部加速',
                              selected: _routingMode == 'global',
                              onTap: () => _switchRoutingMode('global'),
                            ),
                          ],
                        ),
                      ),

                      const SizedBox(height: 10),

                      // Card 1: Region Selector
                      InkWell(
                        borderRadius: BorderRadius.circular(14),
                        onTap: _showNodePickerSheet,
                        child: Container(
                          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                          decoration: BoxDecoration(
                            color: cardBg,
                            borderRadius: BorderRadius.circular(14),
                            border: Border.all(color: borderCol),
                          ),
                          child: Row(
                            children: [
                              Icon(Icons.public_rounded, color: cs.primary, size: 23),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      _selectedNode?.name ??
                                          (_connectedNode != null
                                              ? '自动选择 · ${_connectedNode!.name}'
                                              : '自动选择'),
                                      style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14.5),
                                      overflow: TextOverflow.ellipsis,
                                    ),
                                    const SizedBox(height: 2),
                                    Text(
                                      _selectedNode != null ? '已固定当前节点 · 点击切换' : '按延迟选节点 · 断线自动切换',
                                      style: TextStyle(fontSize: 11.5, color: cs.onSurface.withValues(alpha: 0.56)),
                                    ),
                                  ],
                                ),
                              ),
                              const Icon(Icons.chevron_right_rounded),
                            ],
                          ),
                        ),
                      ),

                      const SizedBox(height: 10),

                      // Card 2: Account / Expiry / Renew
                      InkWell(
                        borderRadius: BorderRadius.circular(14),
                        onTap: _showMembershipSheet,
                        child: Container(
                          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                          decoration: BoxDecoration(
                            color: cardBg,
                            borderRadius: BorderRadius.circular(14),
                            border: Border.all(color: borderCol),
                          ),
                          child: Row(
                            children: [
                              Icon(Icons.workspace_premium_rounded, color: Colors.amber.shade400, size: 23),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Text(
                                      _formatRemaining(sub),
                                      style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15),
                                    ),
                                    const SizedBox(height: 2),
                                    Text(
                                      sub != null
                                          ? '已用 ${_formatBytesSmart(sub.trafficUsedBytes)} · ${sub.planName} · 支持 ${sub.maxDevices} 台设备'
                                          : '开通套餐即可不限速使用',
                                      style: TextStyle(fontSize: 11.5, color: cs.onSurface.withValues(alpha: 0.58)),
                                    ),
                                  ],
                                ),
                              ),
                              Container(
                                padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 7),
                                decoration: BoxDecoration(
                                  gradient: const LinearGradient(
                                    colors: [Color(0xFF00C4F0), Color(0xFF2563EB)],
                                  ),
                                  borderRadius: BorderRadius.circular(20),
                                ),
                                child: const Text(
                                  '续费',
                                  style: TextStyle(color: Colors.white, fontSize: 12.5, fontWeight: FontWeight.w600),
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _modeSegment({
    required String label,
    required String hint,
    required bool selected,
    required VoidCallback onTap,
  }) {
    final cs = Theme.of(context).colorScheme;
    return Expanded(
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 180),
          curve: Curves.easeOutCubic,
          padding: const EdgeInsets.symmetric(vertical: 8),
          decoration: BoxDecoration(
            color: selected ? cs.primary.withValues(alpha: widget.isDark ? 0.2 : 0.14) : Colors.transparent,
            borderRadius: BorderRadius.circular(10),
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Text(
                label,
                style: TextStyle(
                  fontSize: 13.5,
                  fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
                  color: selected ? cs.primary : cs.onSurface.withValues(alpha: 0.78),
                ),
              ),
              const SizedBox(width: 5),
              Text(
                hint,
                style: TextStyle(
                  fontSize: 11,
                  color: selected
                      ? cs.primary.withValues(alpha: 0.8)
                      : cs.onSurface.withValues(alpha: 0.45),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildHeaderMemberBadge({required BuildContext ctx, required SubscriptionInfo? sub}) {
    final cs = Theme.of(ctx).colorScheme;
    final bool isPaidActive = sub != null && sub.status == 'active' && sub.isActive;
    final bool isTrialActive = sub != null && sub.status == 'trial' && sub.isActive;
    final bool isExpired = sub != null && !sub.isActive;

    final Color tint;
    final IconData icon;
    final String label;
    if (isPaidActive) {
      tint = widget.isDark ? const Color(0xFFFBBF24) : const Color(0xFFB45309);
      icon = Icons.workspace_premium_rounded;
      final days = sub.expireAt.difference(DateTime.now()).inDays;
      label = sub.planName.isNotEmpty
          ? (days >= 0 ? '${sub.planName} · 剩${days}d' : sub.planName)
          : (days >= 0 ? 'VIP · 剩${days}d' : 'VIP');
    } else if (isTrialActive) {
      tint = cs.primary;
      icon = Icons.auto_awesome_rounded;
      label = '体验版';
    } else if (isExpired) {
      tint = widget.isDark ? const Color(0xFFFB923C) : const Color(0xFFC2410C);
      icon = Icons.error_outline_rounded;
      label = sub.isTrafficExhausted ? '流量已用尽' : '已到期';
    } else {
      tint = widget.isDark ? const Color(0xFF94A3B8) : const Color(0xFF64748B);
      icon = Icons.workspace_premium_outlined;
      label = '开通会员';
    }

    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: _showMembershipSheet,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
        decoration: BoxDecoration(
          color: tint.withValues(alpha: widget.isDark ? 0.16 : 0.11),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(color: tint.withValues(alpha: 0.38)),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 11.5, color: tint),
            const SizedBox(width: 3),
            Flexible(
              child: Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.w600, color: tint, height: 1.2),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _metricChip(IconData icon, String text, Color color) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(20),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 13, color: color),
          const SizedBox(width: 4),
          Text(text, style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: color)),
        ],
      ),
    );
  }

  Widget _sheetHeader(
    BuildContext ctx, {
    required IconData icon,
    required String title,
    String? subtitle,
    Widget? trailing,
  }) {
    final cs = Theme.of(ctx).colorScheme;
    return Row(
      children: [
        Container(
          width: 36,
          height: 36,
          decoration: BoxDecoration(
            color: cs.primary.withValues(alpha: widget.isDark ? 0.16 : 0.12),
            borderRadius: BorderRadius.circular(11),
          ),
          child: Icon(icon, color: cs.primary, size: 19),
        ),
        const SizedBox(width: 11),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(title, style: const TextStyle(fontSize: 16.5, fontWeight: FontWeight.w700)),
              if (subtitle != null && subtitle.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 1),
                  child: Text(
                    subtitle,
                    style: TextStyle(fontSize: 11.5, color: cs.onSurface.withValues(alpha: 0.56)),
                  ),
                ),
            ],
          ),
        ),
        ?trailing,
        IconButton(
          tooltip: '关闭',
          visualDensity: VisualDensity.compact,
          onPressed: () => Navigator.pop(ctx),
          icon: Icon(Icons.close_rounded, size: 20, color: cs.onSurface.withValues(alpha: 0.6)),
        ),
      ],
    );
  }

  Widget _quickActionTile({
    required BuildContext ctx,
    required IconData icon,
    required String label,
    required VoidCallback onTap,
  }) {
    final cs = Theme.of(ctx).colorScheme;
    final bg = widget.isDark ? const Color(0xFF142036) : const Color(0xFFF8FAFC);
    final border = widget.isDark ? const Color(0xFF24344E) : const Color(0xFFDCE5F0);
    return InkWell(
      borderRadius: BorderRadius.circular(13),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 6),
        decoration: BoxDecoration(
          color: bg,
          borderRadius: BorderRadius.circular(13),
          border: Border.all(color: border),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 20, color: cs.primary),
            const SizedBox(height: 6),
            Text(label, style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600)),
          ],
        ),
      ),
    );
  }

  Future<void> _probeAllNodes() async {
    final snapshot = List<PublicNode>.from(_nodes);
    if (snapshot.isEmpty) return;

    final activeUids = snapshot.map((e) => e.nodeUid).toSet();
    _nodeLatencyMs.removeWhere((uid, _) => !activeUids.contains(uid));
    _probingNodeUids
      ..clear()
      ..addAll(activeUids);
    if (mounted) {
      setState(() {});
      _liveStatsTick.value++;
    }

    Future<void>? tunnelProbe;
    if (_tunnelState == TunnelState.connected && _connectedNode != null) {
      tunnelProbe = _probeActiveTunnel().then((res) {
        if (!mounted) return;
        _activeTunnelRttMs = res.ok ? res.latencyMs : null;
        _liveStatsTick.value++;
      });
    } else {
      _activeTunnelRttMs = null;
    }

    const concurrency = 6;
    for (var i = 0; i < snapshot.length; i += concurrency) {
      final batch = snapshot.sublist(i, min(i + concurrency, snapshot.length));
      await Future.wait(batch.map((n) async {
        final rtt = await _tcpProbeNodeMs(n);
        if (!mounted) return;
        _nodeLatencyMs[n.nodeUid] = rtt;
        _probingNodeUids.remove(n.nodeUid);
        _liveStatsTick.value++;
      }));
    }
    if (tunnelProbe != null) {
      await tunnelProbe;
    }
    _lastNodesRefreshAt = DateTime.now();
    if (mounted) {
      setState(() {});
      _liveStatsTick.value++;
    }
  }

  Future<String?> _refreshNodesAndStatus() async {
    if (_nodeRefreshInProgress) return null;
    _nodeRefreshInProgress = true;
    _liveStatsTick.value++;
    try {
      if (_user == null) {
        await _bootstrapApp();
      } else {
        await _refreshCatalog();
      }
      if (_nodes.isEmpty) {
        return _user == null ? '请先登录后查看线路' : '暂无可用线路，请稍后重试';
      }
      await _probeAllNodes();
      return null;
    } catch (e) {
      return _friendlyError(e);
    } finally {
      _nodeRefreshInProgress = false;
      if (mounted) {
        setState(() {});
        _liveStatsTick.value++;
      }
    }
  }

  String _formatClockTime(DateTime dt) =>
      '${dt.hour.toString().padLeft(2, '0')}:${dt.minute.toString().padLeft(2, '0')}:${dt.second.toString().padLeft(2, '0')}';

  Color _latencyColor(int rttMs) {
    if (rttMs < 120) return const Color(0xFF10B981);
    if (rttMs < 260) return Colors.amber.shade700;
    return const Color(0xFFF97316);
  }

  void _showNodePickerSheet() {
    if (_user == null && _bannerError == null && !_initializing) {
      _showSnack('请先登录后查看可用线路');
      _showAccountSheet();
      return;
    }
    String? loadError;

    Future<void> triggerRefresh() async {
      loadError = await _refreshNodesAndStatus();
      _liveStatsTick.value++;
    }

    var autoTriggered = false;
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => ValueListenableBuilder<int>(
        valueListenable: _liveStatsTick,
        builder: (ctx, _, _) {
          final isRefreshing = _nodeRefreshInProgress;
          if (!autoTriggered && !isRefreshing) {
            final stale = _lastNodesRefreshAt == null ||
                DateTime.now().difference(_lastNodesRefreshAt!) > const Duration(seconds: 30);
            if (_nodes.isEmpty || stale || _nodeLatencyMs.isEmpty) {
              autoTriggered = true;
              WidgetsBinding.instance.addPostFrameCallback((_) {
                if (ctx.mounted) triggerRefresh();
              });
            } else {
              autoTriggered = true;
            }
          }
          final cs = Theme.of(ctx).colorScheme;
          final tileBorder = widget.isDark ? const Color(0xFF24344E) : const Color(0xFFDCE5F0);
          final tileBg = widget.isDark ? const Color(0xFF142036) : const Color(0xFFF8FAFC);
          final isConnected = _tunnelState == TunnelState.connected;
          final reachableCount = _nodes.where((n) => _nodeLatencyMs[n.nodeUid] != null).length;
          final probedCount = _nodes.where((n) => _nodeLatencyMs.containsKey(n.nodeUid)).length;
          final statusLine = _nodes.isEmpty
              ? '正在获取可用线路'
              : isRefreshing
                  ? '正在刷新节点状态与测速...'
                  : _lastNodesRefreshAt != null
                      ? '可达 $reachableCount/${_nodes.length} · ${_formatClockTime(_lastNodesRefreshAt!)} 刷新'
                      : probedCount > 0
                          ? '已测速 $probedCount/${_nodes.length} 条节点'
                          : '共 ${_nodes.length} 条可用节点，点击右上角刷新测速';
          return SafeArea(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(18, 2, 18, 18),
              child: SizedBox(
                height: 460,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    _sheetHeader(
                      ctx,
                      icon: Icons.public_rounded,
                      title: '选择加速地区',
                      subtitle: _nodes.isEmpty ? '正在获取可用线路' : '共 ${_nodes.length} 条节点，展示实时网速与状态',
                      trailing: TextButton.icon(
                        onPressed: isRefreshing ? null : triggerRefresh,
                        style: TextButton.styleFrom(
                          visualDensity: VisualDensity.compact,
                          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
                          backgroundColor: cs.primary.withValues(alpha: widget.isDark ? 0.16 : 0.1),
                          foregroundColor: cs.primary,
                          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
                        ),
                        icon: isRefreshing
                            ? SizedBox(
                                width: 13,
                                height: 13,
                                child: CircularProgressIndicator(strokeWidth: 2, color: cs.primary),
                              )
                            : const Icon(Icons.refresh_rounded, size: 15),
                        label: Text(
                          isRefreshing ? '刷新中' : '刷新状态',
                          style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600),
                        ),
                      ),
                    ),
                    if (isConnected) ...[
                      const SizedBox(height: 10),
                      Container(
                        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                        decoration: BoxDecoration(
                          color: const Color(0xFF10B981).withValues(alpha: widget.isDark ? 0.14 : 0.09),
                          borderRadius: BorderRadius.circular(12),
                          border: Border.all(
                            color: const Color(0xFF10B981).withValues(alpha: 0.35),
                          ),
                        ),
                        child: Row(
                          children: [
                            const Icon(Icons.speed_rounded, size: 15, color: Color(0xFF10B981)),
                            const SizedBox(width: 6),
                            Expanded(
                              child: Text(
                                _connectedNode != null ? '当前：${_connectedNode!.name}' : '当前节点',
                                overflow: TextOverflow.ellipsis,
                                style: const TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600),
                              ),
                            ),
                            if (_vpnSpeedSupported || !_isDesktop) ...[
                              Text(
                                '↓ ${_formatSpeed(_downBytesPerSec)}',
                                style: const TextStyle(
                                  fontSize: 11.5,
                                  fontWeight: FontWeight.w700,
                                  color: Color(0xFF10B981),
                                  fontFeatures: [FontFeature.tabularFigures()],
                                ),
                              ),
                              const SizedBox(width: 8),
                              Text(
                                '↑ ${_formatSpeed(_upBytesPerSec)}',
                                style: TextStyle(
                                  fontSize: 11.5,
                                  fontWeight: FontWeight.w700,
                                  color: widget.isDark ? const Color(0xFF00D1FF) : const Color(0xFF0284C7),
                                  fontFeatures: const [FontFeature.tabularFigures()],
                                ),
                              ),
                            ] else
                              const Text(
                                '已连接',
                                style: TextStyle(fontSize: 11.5, color: Color(0xFF10B981), fontWeight: FontWeight.w600),
                              ),
                          ],
                        ),
                      ),
                    ],
                    const SizedBox(height: 12),
                    InkWell(
                      borderRadius: BorderRadius.circular(14),
                      onTap: () {
                        Navigator.pop(ctx);
                        _selectNode(null);
                      },
                      child: Container(
                        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
                        decoration: BoxDecoration(
                          color: _selectedNode == null
                              ? cs.primary.withValues(alpha: widget.isDark ? 0.14 : 0.1)
                              : tileBg,
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(
                            color: _selectedNode == null ? cs.primary : tileBorder,
                            width: _selectedNode == null ? 1.2 : 1,
                          ),
                        ),
                        child: Row(
                          children: [
                            Container(
                              width: 34,
                              height: 34,
                              decoration: BoxDecoration(
                                color: cs.primary.withValues(alpha: 0.16),
                                borderRadius: BorderRadius.circular(10),
                              ),
                              child: Icon(Icons.auto_awesome_rounded, color: cs.primary, size: 18),
                            ),
                            const SizedBox(width: 12),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  const Text('自动选择', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
                                  Text(
                                    '按延迟选节点，断线时自动切换',
                                    style: TextStyle(fontSize: 11.5, color: cs.onSurface.withValues(alpha: 0.56)),
                                  ),
                                ],
                              ),
                            ),
                            if (_selectedNode == null) Icon(Icons.check_circle_rounded, color: cs.primary, size: 20),
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(height: 8),
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 2),
                      child: Row(
                        children: [
                          Icon(
                            isRefreshing ? Icons.sync_rounded : Icons.schedule_rounded,
                            size: 13,
                            color: cs.onSurface.withValues(alpha: 0.5),
                          ),
                          const SizedBox(width: 4),
                          Text(
                            statusLine,
                            style: TextStyle(fontSize: 11, color: cs.onSurface.withValues(alpha: 0.54)),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 8),
                    Expanded(
                      child: _nodes.isEmpty
                          ? Center(
                              child: isRefreshing
                                  ? const CircularProgressIndicator(strokeWidth: 2.4)
                                  : Column(
                                      mainAxisSize: MainAxisSize.min,
                                      children: [
                                        Icon(
                                          Icons.cloud_off_rounded,
                                          size: 36,
                                          color: cs.onSurface.withValues(alpha: 0.36),
                                        ),
                                        const SizedBox(height: 8),
                                        Text(
                                          loadError ?? '暂无可用线路，请稍后重试',
                                          style: TextStyle(
                                            fontSize: 13,
                                            color: cs.onSurface.withValues(alpha: 0.65),
                                          ),
                                        ),
                                        const SizedBox(height: 12),
                                        OutlinedButton.icon(
                                          onPressed: triggerRefresh,
                                          icon: const Icon(Icons.refresh_rounded, size: 16),
                                          label: const Text('刷新列表'),
                                        ),
                                      ],
                                    ),
                            )
                          : RefreshIndicator(
                              onRefresh: triggerRefresh,
                              child: ListView.separated(
                                physics: const AlwaysScrollableScrollPhysics(),
                                itemCount: _nodes.length,
                                separatorBuilder: (_, _) => const SizedBox(height: 8),
                                itemBuilder: (_, idx) {
                                  final n = _nodes[idx];
                                  final selected = _selectedNode?.nodeUid == n.nodeUid;
                                  final isActiveConn = isConnected && _connectedNode?.nodeUid == n.nodeUid;
                                  final online = n.status == 'online';
                                  final isProbing = _probingNodeUids.contains(n.nodeUid);
                                  final hasProbe = _nodeLatencyMs.containsKey(n.nodeUid);
                                  final rtt = _nodeLatencyMs[n.nodeUid];
                                  final unreachable = hasProbe && rtt == null && !isProbing;
                                  final dotColor = unreachable
                                      ? const Color(0xFFEF4444)
                                      : online
                                          ? const Color(0xFF10B981)
                                          : Colors.amber;
                                  final statusLabel = unreachable
                                      ? '超时'
                                      : online
                                          ? '在线'
                                          : '预警';
                                  return InkWell(
                                    borderRadius: BorderRadius.circular(14),
                                    onTap: () {
                                      Navigator.pop(ctx);
                                      _selectNode(n);
                                    },
                                    child: Container(
                                      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
                                      decoration: BoxDecoration(
                                        color: selected
                                            ? cs.primary.withValues(alpha: widget.isDark ? 0.14 : 0.1)
                                            : tileBg,
                                        borderRadius: BorderRadius.circular(14),
                                        border: Border.all(
                                          color: selected ? cs.primary : tileBorder,
                                          width: selected ? 1.2 : 1,
                                        ),
                                      ),
                                      child: Row(
                                        children: [
                                          Container(
                                            width: 34,
                                            height: 34,
                                            alignment: Alignment.center,
                                            decoration: BoxDecoration(
                                              color: cs.onSurface.withValues(alpha: 0.08),
                                              borderRadius: BorderRadius.circular(10),
                                            ),
                                            child: Text(
                                              n.countryCode,
                                              style: const TextStyle(fontSize: 11.5, fontWeight: FontWeight.w700),
                                            ),
                                          ),
                                          const SizedBox(width: 12),
                                          Expanded(
                                            child: Column(
                                              crossAxisAlignment: CrossAxisAlignment.start,
                                              children: [
                                                Text(
                                                  n.name,
                                                  overflow: TextOverflow.ellipsis,
                                                  style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600),
                                                ),
                                                const SizedBox(height: 2),
                                                Row(
                                                  children: [
                                                    Container(
                                                      width: 6,
                                                      height: 6,
                                                      decoration: BoxDecoration(
                                                        color: dotColor,
                                                        shape: BoxShape.circle,
                                                      ),
                                                    ),
                                                    const SizedBox(width: 5),
                                                    Flexible(
                                                      child: Text(
                                                        '$statusLabel · ${n.groupName.isNotEmpty ? n.groupName : n.region} · 负载 ${n.loadPercent}%',
                                                        overflow: TextOverflow.ellipsis,
                                                        style: TextStyle(fontSize: 11.5, color: cs.onSurface.withValues(alpha: 0.56)),
                                                      ),
                                                    ),
                                                  ],
                                                ),
                                                if (isActiveConn && (_vpnSpeedSupported || !_isDesktop || _activeTunnelRttMs != null)) ...[
                                                  const SizedBox(height: 3),
                                                  Row(
                                                    children: [
                                                      if (_vpnSpeedSupported || !_isDesktop) ...[
                                                        Text(
                                                          '↓ ${_formatSpeed(_downBytesPerSec)}',
                                                          style: const TextStyle(
                                                            fontSize: 11,
                                                            fontWeight: FontWeight.w600,
                                                            color: Color(0xFF10B981),
                                                            fontFeatures: [FontFeature.tabularFigures()],
                                                          ),
                                                        ),
                                                        const SizedBox(width: 8),
                                                        Text(
                                                          '↑ ${_formatSpeed(_upBytesPerSec)}',
                                                          style: TextStyle(
                                                            fontSize: 11,
                                                            fontWeight: FontWeight.w600,
                                                            color: widget.isDark ? const Color(0xFF00D1FF) : const Color(0xFF0284C7),
                                                            fontFeatures: const [FontFeature.tabularFigures()],
                                                          ),
                                                        ),
                                                      ],
                                                      if (_activeTunnelRttMs != null) ...[
                                                        if (_vpnSpeedSupported || !_isDesktop) const SizedBox(width: 8),
                                                        Text(
                                                          '实测 $_activeTunnelRttMs ms',
                                                          style: TextStyle(
                                                            fontSize: 11,
                                                            fontWeight: FontWeight.w600,
                                                            color: _latencyColor(_activeTunnelRttMs!),
                                                            fontFeatures: const [FontFeature.tabularFigures()],
                                                          ),
                                                        ),
                                                      ],
                                                    ],
                                                  ),
                                                ],
                                              ],
                                            ),
                                          ),
                                          const SizedBox(width: 8),
                                          Container(
                                            constraints: const BoxConstraints(minWidth: 52),
                                            padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 4),
                                            decoration: BoxDecoration(
                                              color: isProbing
                                                  ? cs.onSurface.withValues(alpha: 0.06)
                                                  : rtt != null
                                                      ? _latencyColor(rtt).withValues(alpha: 0.12)
                                                      : unreachable
                                                          ? const Color(0xFFEF4444).withValues(alpha: 0.12)
                                                          : cs.onSurface.withValues(alpha: 0.06),
                                              borderRadius: BorderRadius.circular(8),
                                            ),
                                            child: isProbing
                                                ? const Center(
                                                    child: SizedBox(
                                                      width: 11,
                                                      height: 11,
                                                      child: CircularProgressIndicator(strokeWidth: 1.8),
                                                    ),
                                                  )
                                                : Text(
                                                    rtt != null
                                                        ? '$rtt ms'
                                                        : unreachable
                                                            ? '超时'
                                                            : '待测',
                                                    textAlign: TextAlign.center,
                                                    style: TextStyle(
                                                      fontSize: 11,
                                                      fontWeight: FontWeight.w600,
                                                      fontFeatures: const [FontFeature.tabularFigures()],
                                                      color: rtt != null
                                                          ? _latencyColor(rtt)
                                                          : unreachable
                                                              ? const Color(0xFFEF4444)
                                                              : cs.onSurface.withValues(alpha: 0.45),
                                                    ),
                                                  ),
                                          ),
                                          const SizedBox(width: 6),
                                          if (selected)
                                            Icon(Icons.check_circle_rounded, color: cs.primary, size: 20)
                                          else
                                            Icon(Icons.radio_button_unchecked_rounded, color: cs.onSurface.withValues(alpha: 0.28), size: 19),
                                        ],
                                      ),
                                    ),
                                  );
                                },
                              ),
                            ),
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  void _showAccountSheet() {
    final emailCtrl = TextEditingController();
    final passCtrl = TextEditingController();
    final codeCtrl = TextEditingController();
    final inviteCtrl = TextEditingController();
    final isGuest = _user?.isGuest == true;
    // Password-first; when admin enables & verifies SMTP OTP, user can switch to verification code.
    var useCode = false;
    var showInvite = false;
    var submitting = false;
    var sendingCode = false;
    var cooldown = 0;
    Timer? cooldownTimer;
    String? sheetError;

    // Refresh bootstrap flag silently so admin toggle takes effect without restarting app
    _api.bootstrap().then((_) {
      if (mounted &&
          (_emailCodeEnabled != _api.emailCodeEnabled ||
              _passwordResetEnabled != _api.passwordResetEnabled)) {
        setState(() {
          _emailCodeEnabled = _api.emailCodeEnabled;
          _passwordResetEnabled = _api.passwordResetEnabled;
        });
      }
    }).catchError((_) {});

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) {
          final canUseCode = _emailCodeEnabled || _api.emailCodeEnabled;
          final effectiveUseCode = canUseCode && useCode;

          Future<void> handleSendCode() async {
            final email = emailCtrl.text.trim();
            if (!email.contains('@') || email.contains(' ') || !email.split('@').last.contains('.')) {
              setSheet(() => sheetError = '请输入有效的邮箱地址');
              return;
            }
            setSheet(() {
              sendingCode = true;
              sheetError = null;
            });
            try {
              final sec = await _api.sendEmailCode(email);
              cooldownTimer?.cancel();
              cooldown = sec > 0 ? sec : 60;
              cooldownTimer = Timer.periodic(const Duration(seconds: 1), (t) {
                cooldown--;
                if (cooldown <= 0) {
                  t.cancel();
                }
                if (ctx.mounted) setSheet(() {});
              });
              _showSnack('验证码已发送至 $email');
            } catch (e) {
              if (ctx.mounted) {
                setSheet(() => sheetError = _friendlyError(e));
              }
            } finally {
              sendingCode = false;
              if (ctx.mounted) setSheet(() {});
            }
          }

          return SafeArea(
            child: Padding(
              padding: EdgeInsets.fromLTRB(18, 2, 18, MediaQuery.of(ctx).viewInsets.bottom + 20),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  _sheetHeader(
                    ctx,
                    icon: _user != null && !_user!.isGuest ? Icons.person_rounded : Icons.mail_rounded,
                    title: _user != null && !_user!.isGuest ? '账号信息' : '邮箱登录 / 注册',
                    subtitle: _user != null && !_user!.isGuest
                        ? '管理当前账号与邀请码'
                        : (isGuest
                            ? (_user?.subscription != null && _user!.subscription!.isTrialTrafficMode
                                ? '绑定后保留当前 ${_formatGB(_user!.subscription!.remainingTrafficBytes)} 试用流量'
                                : '绑定后保留当前试用流量')
                            : '已注册直登，未注册自动创建'),
                  ),
                  const SizedBox(height: 14),
                  if (_user != null && !_user!.isGuest) ...[
                    Card(
                      margin: EdgeInsets.zero,
                      child: ListTile(
                        leading: Container(
                          width: 36,
                          height: 36,
                          decoration: BoxDecoration(
                            color: Theme.of(ctx).colorScheme.primary.withValues(alpha: 0.14),
                            borderRadius: BorderRadius.circular(10),
                          ),
                          child: Icon(Icons.alternate_email_rounded, size: 19, color: Theme.of(ctx).colorScheme.primary),
                        ),
                        title: Text(_user!.email!, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
                        subtitle: Text('我的邀请码：${_user!.inviteCode}', style: const TextStyle(fontSize: 12)),
                        trailing: FilledButton.tonal(
                          style: FilledButton.styleFrom(
                            visualDensity: VisualDensity.compact,
                            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
                          ),
                          onPressed: () {
                            Clipboard.setData(ClipboardData(text: _user!.inviteCode));
                            _showSnack('已复制邀请码');
                          },
                          child: const Text('复制', style: TextStyle(fontSize: 12)),
                        ),
                      ),
                    ),
                    const SizedBox(height: 14),
                    SizedBox(
                      width: double.infinity,
                      child: OutlinedButton.icon(
                        icon: const Icon(Icons.logout_rounded, size: 17),
                        onPressed: submitting
                            ? null
                            : () async {
                                setSheet(() => submitting = true);
                                if (_tunnelState == TunnelState.connected) {
                                  await _disconnect();
                                }
                                final prefs = await SharedPreferences.getInstance();
                                await prefs.remove('sb_jwt_token');
                                await prefs.setBool('sb_logged_out', true);
                                _api.token = null;
                                if (mounted) {
                                  setState(() {
                                    _user = null;
                                    _onlineSessions = [];
                                    _nodes = [];
                                    _selectedNode = null;
                                    _connectedNode = null;
                                  });
                                }
                                if (ctx.mounted) Navigator.pop(ctx);
                                _showSnack('已退出当前账号');
                              },
                        label: const Text('退出登录 / 切换账号'),
                      ),
                    ),
                  ] else ...[
                    TextField(
                      controller: emailCtrl,
                      keyboardType: TextInputType.emailAddress,
                      enabled: !submitting,
                      decoration: const InputDecoration(
                        labelText: '邮箱地址',
                        prefixIcon: Icon(Icons.mail_outline_rounded, size: 18),
                      ),
                    ),
                    const SizedBox(height: 10),
                    if (!effectiveUseCode)
                      TextField(
                        controller: passCtrl,
                        obscureText: true,
                        enabled: !submitting,
                        decoration: const InputDecoration(
                          labelText: '密码（至少 6 位）',
                          prefixIcon: Icon(Icons.lock_outline_rounded, size: 18),
                        ),
                      )
                    else
                      Row(
                        children: [
                          Expanded(
                            child: TextField(
                              controller: codeCtrl,
                              keyboardType: TextInputType.number,
                              maxLength: 6,
                              enabled: !submitting,
                              decoration: const InputDecoration(
                                counterText: '',
                                labelText: '6 位邮箱验证码',
                                prefixIcon: Icon(Icons.pin_outlined, size: 18),
                              ),
                            ),
                          ),
                          const SizedBox(width: 8),
                          OutlinedButton(
                            onPressed: (sendingCode || cooldown > 0 || submitting) ? null : handleSendCode,
                            child: Text(
                              sendingCode ? '发送中' : (cooldown > 0 ? '${cooldown}s' : '获取验证码'),
                            ),
                          ),
                        ],
                      ),
                    if (showInvite) ...[
                      const SizedBox(height: 10),
                      TextField(
                        controller: inviteCtrl,
                        enabled: !submitting,
                        decoration: const InputDecoration(
                          labelText: '邀请码（选填，新账号有效）',
                          prefixIcon: Icon(Icons.card_giftcard_rounded, size: 18),
                        ),
                      ),
                    ],
                    if (sheetError != null) ...[
                      const SizedBox(height: 10),
                      Container(
                        width: double.infinity,
                        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
                        decoration: BoxDecoration(
                          color: Colors.redAccent.withValues(alpha: widget.isDark ? 0.14 : 0.08),
                          borderRadius: BorderRadius.circular(10),
                          border: Border.all(color: Colors.redAccent.withValues(alpha: 0.35)),
                        ),
                        child: Text(
                          sheetError!,
                          style: TextStyle(
                            color: widget.isDark ? const Color(0xFFFF8A80) : const Color(0xFFC62828),
                            fontSize: 12.5,
                          ),
                        ),
                      ),
                    ],
                    const SizedBox(height: 12),
                    SizedBox(
                      width: double.infinity,
                      child: FilledButton(
                        onPressed: submitting
                            ? null
                            : () async {
                                final email = emailCtrl.text.trim();
                                final pass = passCtrl.text;
                                final code = codeCtrl.text.trim();
                                if (!email.contains('@') || email.contains(' ') || !email.split('@').last.contains('.')) {
                                  setSheet(() => sheetError = '请输入有效的邮箱地址');
                                  return;
                                }
                                if (effectiveUseCode) {
                                  if (code.length != 6) {
                                    setSheet(() => sheetError = '请输入 6 位数字验证码');
                                    return;
                                  }
                                } else if (pass.length < 6) {
                                  setSheet(() => sheetError = '密码长度至少为 6 位');
                                  return;
                                }
                                setSheet(() {
                                  submitting = true;
                                  sheetError = null;
                                });
                                try {
                                  final res = await _api.unifiedEmailAuth(
                                    email: email,
                                    mode: effectiveUseCode ? 'code' : 'password',
                                    password: effectiveUseCode ? '' : pass,
                                    code: effectiveUseCode ? code : '',
                                    inviteCode: inviteCtrl.text.trim(),
                                    deviceUid: _deviceUid,
                                    platform: _platform,
                                    deviceName: _deviceName,
                                  );
                                  final prefs = await SharedPreferences.getInstance();
                                  await prefs.setString('sb_jwt_token', res.token);
                                  await prefs.setBool('sb_logged_out', false);
                                  await _refreshCatalog();
                                  if (mounted) setState(() => _bannerError = null);
                                  if (ctx.mounted) Navigator.pop(ctx);
                                  final tip = res.action == 'bound'
                                      ? '绑定成功，已保留原试用时长'
                                      : (res.action == 'registered' ? '注册并登录成功' : '登录成功');
                                  _showSnack(tip);
                                } catch (e) {
                                  if (ctx.mounted) {
                                    setSheet(() {
                                      submitting = false;
                                      sheetError = _friendlyError(e);
                                    });
                                  }
                                }
                              },
                        child: submitting
                            ? const SizedBox(
                                width: 18,
                                height: 18,
                                child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white),
                              )
                            : const Text('继续'),
                      ),
                    ),
                    const SizedBox(height: 6),
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        if (canUseCode)
                          TextButton(
                            onPressed: submitting
                                ? null
                                : () => setSheet(() {
                                      useCode = !useCode;
                                      sheetError = null;
                                    }),
                            style: TextButton.styleFrom(padding: EdgeInsets.zero, minimumSize: Size.zero),
                            child: Text(
                              effectiveUseCode ? '使用密码登录/注册' : '使用验证码登录/注册',
                              style: const TextStyle(fontSize: 12.5),
                            ),
                          )
                        else if (!effectiveUseCode && (_passwordResetEnabled || _api.passwordResetEnabled))
                          TextButton(
                            onPressed: submitting
                                ? null
                                : () {
                                    final typed = emailCtrl.text.trim();
                                    Navigator.pop(ctx);
                                    _showForgotPasswordSheet(initialEmail: typed);
                                  },
                            style: TextButton.styleFrom(padding: EdgeInsets.zero, minimumSize: Size.zero),
                            child: const Text('忘记密码？', style: TextStyle(fontSize: 12.5)),
                          )
                        else
                          const SizedBox.shrink(),
                        Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            if (canUseCode && !effectiveUseCode && (_passwordResetEnabled || _api.passwordResetEnabled)) ...[
                              TextButton(
                                onPressed: submitting
                                    ? null
                                    : () {
                                        final typed = emailCtrl.text.trim();
                                        Navigator.pop(ctx);
                                        _showForgotPasswordSheet(initialEmail: typed);
                                      },
                                style: TextButton.styleFrom(padding: EdgeInsets.zero, minimumSize: Size.zero),
                                child: const Text('忘记密码？', style: TextStyle(fontSize: 12.5)),
                              ),
                              const SizedBox(width: 12),
                            ],
                            TextButton(
                              onPressed: submitting ? null : () => setSheet(() => showInvite = !showInvite),
                              style: TextButton.styleFrom(padding: EdgeInsets.zero, minimumSize: Size.zero),
                              child: Text(showInvite ? '收起邀请码' : '填写邀请码', style: const TextStyle(fontSize: 12.5)),
                            ),
                          ],
                        ),
                      ],
                    ),
                    const SizedBox(height: 4),
                    Text(
                      isGuest
                          ? '已注册直接登录；未注册会绑定当前账号并保留剩余时长。'
                          : '已注册直接登录；未注册会直接创建账号。',
                      style: TextStyle(
                        fontSize: 11.5,
                        color: Theme.of(ctx).colorScheme.onSurface.withValues(alpha: 0.52),
                      ),
                    ),
                  ],
                ],
              ),
            ),
          );
        },
      ),
    ).whenComplete(() {
      cooldownTimer?.cancel();
    });
  }

  void _showForgotPasswordSheet({String initialEmail = ''}) {
    final emailCtrl = TextEditingController(text: initialEmail);
    final codeCtrl = TextEditingController();
    final passCtrl = TextEditingController();
    final confirmCtrl = TextEditingController();
    var sending = false;
    var submitting = false;
    var cooldown = 0;
    Timer? cooldownTimer;
    String? errText;

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) {
          Future<void> handleSend() async {
            final email = emailCtrl.text.trim();
            if (!email.contains('@') || email.contains(' ') || !email.split('@').last.contains('.')) {
              setSheet(() => errText = '请输入有效的邮箱地址');
              return;
            }
            setSheet(() {
              sending = true;
              errText = null;
            });
            try {
              final sec = await _api.sendPasswordResetCode(email);
              cooldownTimer?.cancel();
              cooldown = sec > 0 ? sec : 60;
              cooldownTimer = Timer.periodic(const Duration(seconds: 1), (t) {
                cooldown--;
                if (cooldown <= 0) t.cancel();
                if (ctx.mounted) setSheet(() {});
              });
              _showSnack('找回密码验证码已发送至 $email');
            } catch (e) {
              if (ctx.mounted) setSheet(() => errText = _friendlyError(e));
            } finally {
              sending = false;
              if (ctx.mounted) setSheet(() {});
            }
          }

          Future<void> handleReset() async {
            final email = emailCtrl.text.trim();
            final code = codeCtrl.text.trim();
            final pw = passCtrl.text;
            final cf = confirmCtrl.text;
            if (!email.contains('@') || email.contains(' ') || !email.split('@').last.contains('.')) {
              setSheet(() => errText = '请输入有效的邮箱地址');
              return;
            }
            if (code.length != 6) {
              setSheet(() => errText = '请输入 6 位数字验证码');
              return;
            }
            if (pw.length < 6) {
              setSheet(() => errText = '新密码长度至少为 6 位');
              return;
            }
            if (pw != cf) {
              setSheet(() => errText = '两次输入的密码不一致');
              return;
            }
            setSheet(() {
              submitting = true;
              errText = null;
            });
            try {
              await _api.resetPassword(email: email, code: code, newPassword: pw);
              if (ctx.mounted) Navigator.pop(ctx);
              _showSnack('密码已重置，请使用新密码登录');
              if (mounted) _showAccountSheet();
            } catch (e) {
              if (ctx.mounted) {
                setSheet(() {
                  submitting = false;
                  errText = _friendlyError(e);
                });
              }
            }
          }

          return SafeArea(
            child: Padding(
              padding: EdgeInsets.fromLTRB(18, 2, 18, MediaQuery.of(ctx).viewInsets.bottom + 20),
              child: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    _sheetHeader(
                      ctx,
                      icon: Icons.lock_reset_rounded,
                      title: '找回密码',
                      subtitle: '通过注册邮箱验证后重置密码，并下线旧设备',
                    ),
                    const SizedBox(height: 14),
                    TextField(
                      controller: emailCtrl,
                      keyboardType: TextInputType.emailAddress,
                      enabled: !submitting,
                      decoration: const InputDecoration(
                        labelText: '注册邮箱',
                        prefixIcon: Icon(Icons.mail_outline_rounded, size: 18),
                      ),
                    ),
                    const SizedBox(height: 10),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: codeCtrl,
                            keyboardType: TextInputType.number,
                            maxLength: 6,
                            enabled: !submitting,
                            decoration: const InputDecoration(
                              counterText: '',
                              labelText: '6 位邮箱验证码',
                              prefixIcon: Icon(Icons.pin_outlined, size: 18),
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        OutlinedButton(
                          onPressed: (sending || cooldown > 0 || submitting) ? null : handleSend,
                          child: Text(sending ? '发送中' : (cooldown > 0 ? '${cooldown}s' : '获取验证码')),
                        ),
                      ],
                    ),
                    const SizedBox(height: 10),
                    TextField(
                      controller: passCtrl,
                      obscureText: true,
                      enabled: !submitting,
                      decoration: const InputDecoration(
                        labelText: '新密码（至少 6 位）',
                        prefixIcon: Icon(Icons.lock_outline_rounded, size: 18),
                      ),
                    ),
                    const SizedBox(height: 10),
                    TextField(
                      controller: confirmCtrl,
                      obscureText: true,
                      enabled: !submitting,
                      decoration: const InputDecoration(
                        labelText: '确认新密码',
                        prefixIcon: Icon(Icons.lock_outline_rounded, size: 18),
                      ),
                    ),
                    if (errText != null) ...[
                      const SizedBox(height: 10),
                      Container(
                        width: double.infinity,
                        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
                        decoration: BoxDecoration(
                          color: Colors.redAccent.withValues(alpha: widget.isDark ? 0.14 : 0.08),
                          borderRadius: BorderRadius.circular(10),
                          border: Border.all(color: Colors.redAccent.withValues(alpha: 0.35)),
                        ),
                        child: Text(
                          errText!,
                          style: TextStyle(
                            color: widget.isDark ? const Color(0xFFFF8A80) : const Color(0xFFC62828),
                            fontSize: 12.5,
                          ),
                        ),
                      ),
                    ],
                    const SizedBox(height: 14),
                    SizedBox(
                      width: double.infinity,
                      child: FilledButton(
                        onPressed: submitting ? null : handleReset,
                        child: submitting
                            ? const SizedBox(
                                width: 18,
                                height: 18,
                                child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white),
                              )
                            : const Text('重置密码'),
                      ),
                    ),
                    const SizedBox(height: 6),
                    Center(
                      child: TextButton(
                        onPressed: submitting
                            ? null
                            : () {
                                Navigator.pop(ctx);
                                _showAccountSheet();
                              },
                        child: const Text('返回登录', style: TextStyle(fontSize: 12.5)),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    ).whenComplete(() {
      cooldownTimer?.cancel();
    });
  }

  Future<void> _checkAndPromptUpdate({bool silent = false}) async {
    try {
      final rel = await _api.checkLatestRelease(_platform, _appVersionCode, arch: _appArch);
      final hasUpdate = (rel['has_update'] as bool?) ?? false;
      final releaseMap = rel['release'] as Map<String, dynamic>?;
      if (!hasUpdate || releaseMap == null) {
        if (!silent) _showSnack('已是最新版本 (v$_appVersionName)');
        return;
      }
      if (!mounted) return;
      final forceUpdate = (releaseMap['force_update'] as bool?) ?? false;
      await _showUpdateDialog(releaseMap, forceUpdate: forceUpdate);
    } catch (_) {
      if (!silent) _showSnack('检查更新失败，请稍后重试');
    }
  }

  Future<void> _showUpdateDialog(Map<String, dynamic> release, {required bool forceUpdate}) async {
    final newVersion = (release['version'] as String?) ?? '';
    final fileName = (release['file_name'] as String?) ?? '';
    final downloadUrl = (release['download_url'] as String?) ?? '';
    final sha256 = (release['sha256'] as String?) ?? '';
    final changelog = (release['changelog'] as String?) ?? '';
    final totalBytes = (release['file_size_bytes'] as num?)?.toInt() ?? 0;
    final releaseArch = ((release['arch'] as String?) ?? '').trim().toLowerCase();
    final macArchLabel = _platform == 'macos'
        ? (releaseArch == 'arm64'
            ? 'Apple Silicon (arm64)'
            : (releaseArch == 'x64' || releaseArch == 'x86_64' ? 'Intel (x64)' : ''))
        : '';

    var downloading = false;
    var stage = '';
    double? fraction;
    var progressText = '';
    String? errorText;

    await showDialog<void>(
      context: context,
      barrierDismissible: !forceUpdate,
      builder: (dCtx) => StatefulBuilder(
        builder: (dCtx, setDlg) {
          final cs = Theme.of(dCtx).colorScheme;
          Future<void> startUpdate() async {
            if (downloadUrl.trim().isEmpty) {
              setDlg(() => errorText = '未配置安装包下载地址');
              return;
            }
            setDlg(() {
              downloading = true;
              stage = 'downloading';
              fraction = 0;
              progressText = '准备下载...';
              errorText = null;
            });
            try {
              final path = await AppUpdater.downloadAndVerify(
                url: downloadUrl,
                fileName: fileName,
                expectedSha256: sha256,
                expectedBytes: totalBytes,
                onProgress: (p) {
                  if (!dCtx.mounted) return;
                  setDlg(() {
                    stage = p.stage;
                    fraction = p.fraction;
                    if (p.stage == 'verifying') {
                      progressText = '正在校验安装包完整性 (SHA-256)...';
                    } else if (p.stage == 'ready') {
                      progressText = '校验通过，正在启动安装...';
                    } else if (p.totalBytes > 0) {
                      final mb = (p.receivedBytes / (1024 * 1024)).toStringAsFixed(1);
                      final tot = (p.totalBytes / (1024 * 1024)).toStringAsFixed(1);
                      progressText = '下载中 $mb / $tot MB';
                    } else {
                      progressText = '已下载 ${(p.receivedBytes / (1024 * 1024)).toStringAsFixed(1)} MB';
                    }
                  });
                },
              );
              final res = await AppUpdater.installUpdate(path);
              if (!dCtx.mounted) return;
              if (res.needPermission) {
                setDlg(() {
                  downloading = false;
                  errorText = '请在系统设置中允许“安装未知应用”，然后再次点击立即更新';
                });
              } else if (!res.started) {
                setDlg(() {
                  downloading = false;
                  errorText = res.error ?? '未能启动安装程序';
                });
              } else if (!forceUpdate) {
                Navigator.pop(dCtx);
              }
            } catch (e) {
              if (!dCtx.mounted) return;
              setDlg(() {
                downloading = false;
                errorText = _friendlyError(e);
              });
            }
          }

          return PopScope(
            canPop: !forceUpdate && !downloading,
            child: AlertDialog(
              title: Row(
                children: [
                  Container(
                    width: 34,
                    height: 34,
                    decoration: BoxDecoration(
                      color: cs.primary.withValues(alpha: 0.14),
                      borderRadius: BorderRadius.circular(10),
                    ),
                    child: Icon(Icons.system_update_rounded, color: cs.primary, size: 19),
                  ),
                  const SizedBox(width: 10),
                  Expanded(child: Text(forceUpdate ? '需要更新到 v$newVersion' : '发现新版本 v$newVersion')),
                ],
              ),
              content: SizedBox(
                width: 340,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Container(
                          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                          decoration: BoxDecoration(
                            color: cs.primary.withValues(alpha: 0.12),
                            borderRadius: BorderRadius.circular(8),
                          ),
                          child: Text(
                            'v$_appVersionName → v$newVersion',
                            style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: cs.primary),
                          ),
                        ),
                        const SizedBox(width: 8),
                        if (totalBytes > 0)
                          Text(
                            '${(totalBytes / (1024 * 1024)).toStringAsFixed(1)} MB',
                            style: TextStyle(fontSize: 12, color: cs.onSurface.withValues(alpha: 0.6)),
                          ),
                        if (macArchLabel.isNotEmpty) ...[
                          const SizedBox(width: 8),
                          Flexible(
                            child: Text(
                              macArchLabel,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 11.5, color: cs.onSurface.withValues(alpha: 0.65)),
                            ),
                          ),
                        ],
                      ],
                    ),
                    if (changelog.trim().isNotEmpty) ...[
                      const SizedBox(height: 12),
                      Container(
                        width: double.infinity,
                        constraints: const BoxConstraints(maxHeight: 140),
                        padding: const EdgeInsets.all(11),
                        decoration: BoxDecoration(
                          color: widget.isDark ? const Color(0xFF142036) : const Color(0xFFF8FAFC),
                          borderRadius: BorderRadius.circular(12),
                          border: Border.all(
                            color: widget.isDark ? const Color(0xFF24344E) : const Color(0xFFDCE5F0),
                          ),
                        ),
                        child: SingleChildScrollView(
                          child: Text(changelog, style: const TextStyle(fontSize: 12.5, height: 1.55)),
                        ),
                      ),
                    ],
                    if (downloading) ...[
                      const SizedBox(height: 14),
                      ClipRRect(
                        borderRadius: BorderRadius.circular(6),
                        child: LinearProgressIndicator(
                          value: stage == 'verifying' ? null : fraction,
                          minHeight: 7,
                        ),
                      ),
                      const SizedBox(height: 6),
                      Text(
                        progressText,
                        style: TextStyle(fontSize: 11.5, color: cs.onSurface.withValues(alpha: 0.7)),
                      ),
                    ],
                    if (errorText != null) ...[
                      const SizedBox(height: 10),
                      Text(
                        errorText!,
                        style: TextStyle(
                          fontSize: 12,
                          color: widget.isDark ? const Color(0xFFFF8A80) : const Color(0xFFC62828),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              actions: [
                if (!forceUpdate && !downloading)
                  TextButton(
                    onPressed: () => Navigator.pop(dCtx),
                    child: const Text('暂不更新'),
                  ),
                FilledButton(
                  onPressed: downloading ? null : startUpdate,
                  child: Text(downloading ? '更新中...' : '立即更新'),
                ),
              ],
            ),
          );
        },
      ),
    );
  }

  static const MethodChannel _nativeChannel = MethodChannel('com.swiftbird.vpn/native');

  Future<bool> _openExternalUrl(String url) async {
    if (url.trim().isEmpty) return false;
    try {
      final ok = await _nativeChannel.invokeMethod<bool>('openExternalUrl', {'url': url.trim()});
      return ok ?? false;
    } catch (_) {
      return false;
    }
  }

  List<PaymentMethodItem> _visiblePaymentMethods() {
    return _api.paymentMethods.where((m) {
      if (m.channel == 'apple_iap') return Platform.isIOS || Platform.isMacOS;
      if (m.channel == 'google_play') return Platform.isAndroid;
      return true;
    }).toList();
  }

  Future<void> _showPaymentCheckoutDialog({
    required String orderNo,
    required String planName,
    required String channel,
    required Map<String, dynamic> checkout,
  }) async {
    final qrDataUrl = (checkout['qr_image_data_url'] as String?) ?? '';
    Uint8List? qrBytes;
    if (qrDataUrl.startsWith('data:image/') && qrDataUrl.contains(',')) {
      try {
        qrBytes = base64Decode(qrDataUrl.split(',').last);
      } catch (_) {}
    }
    final appScheme = (checkout['app_scheme'] as String?) ?? '';
    final fallbackUrl = (checkout['checkout_url'] as String?) ??
        (checkout['h5_url'] as String?) ??
        (checkout['wap_url'] as String?) ??
        (checkout['pay_url'] as String?) ??
        '';
    final usdtAmount = (checkout['usdt_amount'] as String?) ?? '';
    final walletAddr = (checkout['wallet_address'] as String?) ?? '';
    final amountCents = (checkout['amount_cents'] as num?)?.toInt() ?? 0;

    Future<void> launchPay() async {
      var opened = false;
      if (appScheme.isNotEmpty) {
        opened = await _openExternalUrl(appScheme);
      }
      if (!opened && fallbackUrl.isNotEmpty && fallbackUrl != appScheme) {
        opened = await _openExternalUrl(fallbackUrl);
      }
      if (!opened && (appScheme.isNotEmpty || fallbackUrl.isNotEmpty)) {
        _showSnack('未找到对应支付应用，可复制链接或改用扫码付款');
      }
    }

    if (qrBytes == null && (appScheme.isNotEmpty || fallbackUrl.isNotEmpty)) {
      await launchPay();
    }

    Timer? pollTimer;
    var checking = false;

    if (!mounted) return;
    await showDialog<void>(
      context: context,
      barrierDismissible: true,
      builder: (dCtx) {
        return StatefulBuilder(
          builder: (dCtx, setDlg) {
            pollTimer ??= Timer.periodic(const Duration(seconds: 3), (_) async {
              if (checking || !dCtx.mounted) return;
              checking = true;
              try {
                final paid = await _api.isOrderPaid(orderNo);
                if (paid && dCtx.mounted) {
                  pollTimer?.cancel();
                  await _refreshCatalog();
                  if (dCtx.mounted) Navigator.pop(dCtx);
                  _showSnack('支付成功，已开通 $planName');
                }
              } catch (_) {
              } finally {
                checking = false;
              }
            });

            return AlertDialog(
              title: Row(
                children: [
                  Container(
                    width: 34,
                    height: 34,
                    decoration: BoxDecoration(
                      color: Theme.of(dCtx).colorScheme.primary.withValues(alpha: 0.14),
                      borderRadius: BorderRadius.circular(10),
                    ),
                    child: Icon(
                      qrBytes != null ? Icons.qr_code_2_rounded : Icons.payments_rounded,
                      color: Theme.of(dCtx).colorScheme.primary,
                      size: 19,
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(child: Text(qrBytes != null ? '请扫码完成支付' : '等待支付确认')),
                ],
              ),
              content: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Container(
                      width: double.infinity,
                      padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 14),
                      decoration: BoxDecoration(
                        color: widget.isDark ? const Color(0xFF142036) : const Color(0xFFF8FAFC),
                        borderRadius: BorderRadius.circular(14),
                        border: Border.all(
                          color: widget.isDark ? const Color(0xFF24344E) : const Color(0xFFDCE5F0),
                        ),
                      ),
                      child: Column(
                        children: [
                          Text(
                            usdtAmount.isNotEmpty
                                ? '$usdtAmount USDT (TRC20)'
                                : '¥${(amountCents / 100).toStringAsFixed(2)}',
                            style: const TextStyle(fontSize: 24, fontWeight: FontWeight.w800),
                          ),
                          const SizedBox(height: 4),
                          Text(planName, style: TextStyle(fontSize: 12.5, color: Theme.of(dCtx).colorScheme.onSurface.withValues(alpha: 0.65))),
                        ],
                      ),
                    ),
                    if (qrBytes != null) ...[
                      const SizedBox(height: 14),
                      Container(
                        padding: const EdgeInsets.all(10),
                        decoration: BoxDecoration(
                          color: Colors.white,
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(color: const Color(0xFFDCE5F0)),
                        ),
                        child: Image.memory(qrBytes, width: 196, height: 196),
                      ),
                    ],
                    if (walletAddr.isNotEmpty) ...[
                      const SizedBox(height: 10),
                      SelectableText(walletAddr, style: const TextStyle(fontSize: 11.5)),
                      TextButton.icon(
                        onPressed: () {
                          Clipboard.setData(ClipboardData(text: walletAddr));
                          _showSnack('已复制收款地址');
                        },
                        icon: const Icon(Icons.copy, size: 14),
                        label: const Text('复制地址'),
                      ),
                    ],
                    if (appScheme.isNotEmpty || fallbackUrl.isNotEmpty) ...[
                      const SizedBox(height: 10),
                      FilledButton.tonal(
                        onPressed: launchPay,
                        child: Text(channel == 'alipay'
                            ? '打开支付宝支付'
                            : channel == 'wechat'
                                ? '打开微信支付'
                                : '打开支付页面'),
                      ),
                    ],
                    const SizedBox(height: 10),
                    Text(
                      '每 3 秒刷新一次支付状态',
                      style: TextStyle(fontSize: 11.5, color: Theme.of(dCtx).colorScheme.onSurface.withValues(alpha: 0.55)),
                    ),
                  ],
                ),
              ),
              actions: [
                TextButton(
                  onPressed: () => Navigator.pop(dCtx),
                  child: const Text('关闭'),
                ),
                FilledButton(
                  onPressed: () async {
                    try {
                      final paid = await _api.isOrderPaid(orderNo);
                      if (paid) {
                        pollTimer?.cancel();
                        await _refreshCatalog();
                        if (dCtx.mounted) Navigator.pop(dCtx);
                        _showSnack('支付成功，已开通 $planName');
                      } else {
                        _showSnack('暂未收到支付回调，请稍候片刻');
                      }
                    } catch (_) {
                      _showSnack('查询失败，请稍后重试');
                    }
                  },
                  child: const Text('我已支付'),
                ),
              ],
            );
          },
        );
      },
    );
    pollTimer?.cancel();
  }

  void _showMembershipSheet() {
    if (_user == null) {
      _showSnack('请先登录或注册账号');
      _showAccountSheet();
      return;
    }
    final codeCtrl = TextEditingController();
    final couponCtrl = TextEditingController();
    var appliedCoupon = '';
    var couponHint = '';
    var discountByPlan = <int, int>{};
    var methods = _visiblePaymentMethods();
    var selectedChannel = methods.isNotEmpty ? methods.first.channel : '';
    var selectedMode = methods.isNotEmpty && methods.first.supportsApp ? 'app' : 'qr';
    var syncedBootstrap = false;
    var buyingPlanId = 0;

    final sub = _user?.subscription;

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) {
          if (!syncedBootstrap) {
            syncedBootstrap = true;
            WidgetsBinding.instance.addPostFrameCallback((_) async {
              try {
                await _api.bootstrap();
                if (!ctx.mounted) return;
                final next = _visiblePaymentMethods();
                setSheet(() {
                  methods = next;
                  if (methods.isEmpty) {
                    selectedChannel = '';
                  } else if (!methods.any((m) => m.channel == selectedChannel)) {
                    selectedChannel = methods.first.channel;
                    selectedMode = methods.first.supportsApp ? 'app' : 'qr';
                  }
                });
              } catch (_) {}
            });
          }

          final activeMethod = methods.where((m) => m.channel == selectedChannel).cast<PaymentMethodItem?>().firstWhere((_) => true, orElse: () => null);

          return SafeArea(
            child: Padding(
              padding: EdgeInsets.fromLTRB(18, 2, 18, MediaQuery.of(ctx).viewInsets.bottom + 20),
              child: SingleChildScrollView(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    _sheetHeader(
                      ctx,
                      icon: Icons.workspace_premium_rounded,
                      title: '套餐与续费',
                      subtitle: sub != null ? '${sub.planName} · 支持 ${sub.maxDevices} 台设备' : '选择适合你的套餐',
                    ),
                    if (sub != null) ...[
                      const SizedBox(height: 12),
                      Container(
                        padding: const EdgeInsets.all(13),
                        decoration: BoxDecoration(
                          color: widget.isDark ? const Color(0xFF142036) : const Color(0xFFF8FAFC),
                          borderRadius: BorderRadius.circular(14),
                          border: Border.all(
                            color: widget.isDark ? const Color(0xFF24344E) : const Color(0xFFDCE5F0),
                          ),
                        ),
                        child: Column(
                          children: [
                            Row(
                              children: [
                                Text(
                                  _formatRemaining(sub),
                                  style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w700),
                                ),
                                const Spacer(),
                                Text(
                                  '已用 ${_formatBytesSmart(sub.trafficUsedBytes)} / ${_formatGB(sub.trafficQuotaBytes)}',
                                  style: TextStyle(
                                    fontSize: 11.5,
                                    color: Theme.of(ctx).colorScheme.onSurface.withValues(alpha: 0.62),
                                  ),
                                ),
                              ],
                            ),
                            const SizedBox(height: 9),
                            ClipRRect(
                              borderRadius: BorderRadius.circular(6),
                              child: LinearProgressIndicator(value: sub.usageRatio, minHeight: 6),
                            ),
                          ],
                        ),
                      ),
                    ],
                    const SizedBox(height: 12),
                    if (methods.isEmpty)
                      Container(
                        width: double.infinity,
                        padding: const EdgeInsets.all(10),
                        decoration: BoxDecoration(
                          borderRadius: BorderRadius.circular(8),
                          border: Border.all(color: Theme.of(ctx).dividerColor),
                        ),
                        child: Text(
                          '暂未开启在线支付，请使用下方兑换码或联系客服',
                          style: TextStyle(fontSize: 12.5, color: Theme.of(ctx).colorScheme.onSurface.withValues(alpha: 0.7)),
                        ),
                      )
                    else ...[
                      Wrap(
                        spacing: 8,
                        runSpacing: 6,
                        children: methods.map((m) {
                          final selected = m.channel == selectedChannel;
                          return ChoiceChip(
                            label: Text(m.name, style: const TextStyle(fontSize: 12.5)),
                            selected: selected,
                            onSelected: (_) {
                              setSheet(() {
                                selectedChannel = m.channel;
                                if (m.supportsApp && !m.supportsQr) {
                                  selectedMode = 'app';
                                } else if (m.supportsQr && !m.supportsApp) {
                                  selectedMode = 'qr';
                                } else if (m.supportsApp && m.supportsQr) {
                                  selectedMode = (Platform.isAndroid || Platform.isIOS) ? 'app' : 'qr';
                                }
                              });
                            },
                          );
                        }).toList(),
                      ),
                      if (activeMethod != null && activeMethod.supportsApp && activeMethod.supportsQr) ...[
                        const SizedBox(height: 8),
                        SegmentedButton<String>(
                          segments: const [
                            ButtonSegment(value: 'app', label: Text('App 跳转支付'), icon: Icon(Icons.open_in_new, size: 15)),
                            ButtonSegment(value: 'qr', label: Text('二维码付款'), icon: Icon(Icons.qr_code_2, size: 15)),
                          ],
                          selected: {selectedMode},
                          onSelectionChanged: (s) => setSheet(() => selectedMode = s.first),
                        ),
                      ],
                    ],
                    const SizedBox(height: 12),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: couponCtrl,
                            decoration: const InputDecoration(
                              hintText: '优惠码（选填）',
                              prefixIcon: Icon(Icons.confirmation_number_outlined, size: 17),
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        OutlinedButton(
                          onPressed: () async {
                            final code = couponCtrl.text.trim();
                            if (code.isEmpty) {
                              setSheet(() {
                                discountByPlan = {};
                                appliedCoupon = '';
                                couponHint = '';
                              });
                              return;
                            }
                            if (_plans.isEmpty) return;
                            final nextMap = <int, int>{};
                            final ineligible = <String>[];
                            String hint = '';
                            for (final p in _plans) {
                              try {
                                final res = await _api.validateCoupon(code, p.id);
                                nextMap[p.id] = (res['discount_cents'] as num?)?.toInt() ?? 0;
                              } catch (e) {
                                ineligible.add(p.name);
                                hint = e.toString().replaceFirst('Exception: ', '');
                              }
                            }
                            setSheet(() {
                              discountByPlan = nextMap;
                              appliedCoupon = nextMap.isNotEmpty ? code : '';
                              if (nextMap.isEmpty) {
                                couponHint = hint.isEmpty ? '优惠码不可用' : hint;
                              } else if (ineligible.isNotEmpty) {
                                couponHint = '优惠码已生效（${ineligible.join("、")}未达门槛或不可用）';
                              } else {
                                couponHint = '优惠码已生效，全档套餐立享折扣';
                              }
                            });
                          },
                          child: const Text('使用'),
                        ),
                      ],
                    ),
                    Padding(
                      padding: const EdgeInsets.only(top: 5),
                      child: Text(
                        '优惠码不与邀请返佣叠加',
                        style: TextStyle(
                          fontSize: 11.5,
                          color: Theme.of(ctx).colorScheme.onSurface.withValues(alpha: 0.55),
                        ),
                      ),
                    ),
                    if (couponHint.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 6),
                        child: Text(
                          couponHint,
                          style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w500,
                            color: appliedCoupon.isNotEmpty
                                ? (widget.isDark ? const Color(0xFF34D399) : const Color(0xFF047857))
                                : (widget.isDark ? const Color(0xFFFBBF24) : const Color(0xFFB45309)),
                          ),
                        ),
                      ),
                    const SizedBox(height: 10),
                    ..._plans.map((p) {
                      final disc = discountByPlan[p.id] ?? 0;
                      final finalYuan = ((p.priceCents - disc) / 100).toStringAsFixed(disc > 0 ? 2 : 0);
                      final isBusy = buyingPlanId == p.id;
                      return Card(
                        margin: const EdgeInsets.only(bottom: 8),
                        child: ListTile(
                          dense: true,
                          title: Text(
                            disc > 0
                                ? '${p.name} · ¥$finalYuan（原价 ¥${(p.priceCents / 100).toStringAsFixed(0)}）'
                                : '${p.name} · ¥$finalYuan',
                          ),
                          subtitle: Text(
                            p.monthlyTrafficBytes > 0
                                ? '${p.durationDays} 天 · ${_formatGB(p.monthlyTrafficBytes)}/月 · 支持 ${p.maxDevices} 台设备'
                                : '${p.durationDays} 天 · 支持 ${p.maxDevices} 台设备',
                          ),
                          trailing: FilledButton(
                            onPressed: (selectedChannel.isEmpty || isBusy)
                                ? null
                                : () async {
                                    setSheet(() => buyingPlanId = p.id);
                                    try {
                                      if (selectedChannel == 'sandbox') {
                                        await _api.sandboxPurchasePlan(p.id, couponCode: appliedCoupon);
                                        await _refreshCatalog();
                                        if (ctx.mounted) Navigator.pop(ctx);
                                        _showSnack('已开通 ${p.name}');
                                      } else {
                                        final modeToSend = (selectedChannel == 'alipay' || selectedChannel == 'wechat')
                                            ? selectedMode
                                            : selectedChannel == 'stripe'
                                                ? 'web'
                                                : '';
                                        final created = await _api.createOrder(
                                          planId: p.id,
                                          channel: selectedChannel,
                                          payMode: modeToSend,
                                          couponCode: appliedCoupon,
                                        );
                                        if (ctx.mounted) Navigator.pop(ctx);
                                        await _showPaymentCheckoutDialog(
                                          orderNo: created.orderNo,
                                          planName: p.name,
                                          channel: selectedChannel,
                                          checkout: created.checkout,
                                        );
                                      }
                                    } catch (e) {
                                      _showSnack(e.toString().replaceFirst('Exception: ', ''));
                                    } finally {
                                      if (ctx.mounted) setSheet(() => buyingPlanId = 0);
                                    }
                                  },
                            child: Text(isBusy ? '处理中' : '购买'),
                          ),
                        ),
                      );
                    }),
                    const Divider(height: 20),
                    const Text('使用兑换码', style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w600)),
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: codeCtrl,
                            decoration: const InputDecoration(
                              hintText: '输入兑换码',
                              prefixIcon: Icon(Icons.redeem_rounded, size: 17),
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        FilledButton.tonal(
                          onPressed: () async {
                            try {
                              await _api.redeemCode(codeCtrl.text.trim());
                              await _refreshCatalog();
                              if (ctx.mounted) Navigator.pop(ctx);
                              _showSnack('兑换成功');
                            } catch (e) {
                              _showSnack(e.toString().replaceFirst('Exception: ', ''));
                            }
                          },
                          child: const Text('兑换'),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  void _showMoreSheet() {
    final urlCtrl = TextEditingController(text: _apiBaseUrl);
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheetState) => SafeArea(
          child: Padding(
            padding: EdgeInsets.fromLTRB(18, 2, 18, MediaQuery.of(ctx).viewInsets.bottom + 20),
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  _sheetHeader(
                    ctx,
                    icon: Icons.tune_rounded,
                    title: '设置与工具',
                    subtitle: _user?.email ?? '试用账号',
                  ),
                  const SizedBox(height: 12),
                  Card(
                    margin: EdgeInsets.zero,
                    child: Column(
                      children: [
                        SwitchListTile(
                          dense: true,
                          contentPadding: const EdgeInsets.symmetric(horizontal: 14),
                          secondary: const Icon(Icons.shield_outlined, size: 20),
                          title: const Text('断网保护', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
                          subtitle: const Text('意外断开时防止流量直连泄漏', style: TextStyle(fontSize: 11.5)),
                          value: _killSwitch,
                          onChanged: (v) async {
                            setSheetState(() => _killSwitch = v);
                            setState(() {});
                            final prefs = await SharedPreferences.getInstance();
                            await prefs.setBool('sb_kill_switch', v);
                          },
                        ),
                        const Divider(height: 1),
                        if (Platform.isWindows || Platform.isMacOS) ...[
                          SwitchListTile(
                            dense: true,
                            contentPadding: const EdgeInsets.symmetric(horizontal: 14),
                            secondary: const Icon(Icons.lan_rounded, size: 20),
                            title: const Text('虚拟网卡 (TUN) 模式', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
                            subtitle: const Text('透明接管全部海外软件/游戏/终端，不受代理环境变量影响', style: TextStyle(fontSize: 11.5)),
                            value: _proxyMode == 'tun',
                            onChanged: (v) async {
                              final nextMode = v ? 'tun' : 'system_proxy';
                              setSheetState(() => _proxyMode = nextMode);
                              setState(() {});
                              final prefs = await SharedPreferences.getInstance();
                              await prefs.setString('sb_proxy_mode', nextMode);
                              if (_tunnelState == TunnelState.connected) {
                                if (ctx.mounted) Navigator.pop(ctx);
                                await _connect(silentSnack: v ? '已切换至虚拟网卡 (TUN) 模式' : '已切换至系统代理模式');
                              }
                            },
                          ),
                          const Divider(height: 1),
                        ],
                        SwitchListTile(
                          dense: true,
                          contentPadding: const EdgeInsets.symmetric(horizontal: 14),
                          secondary: const Icon(Icons.dark_mode_outlined, size: 20),
                          title: const Text('深色外观', style: TextStyle(fontSize: 14, fontWeight: FontWeight.w500)),
                          value: widget.isDark,
                          onChanged: (_) {
                            widget.onToggleTheme();
                            setSheetState(() {});
                          },
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(height: 12),
                  Row(
                    children: [
                      Expanded(
                        child: _quickActionTile(
                          ctx: ctx,
                          icon: Icons.campaign_rounded,
                          label: '系统公告',
                          onTap: () {
                            Navigator.pop(ctx);
                            _showAnnouncementsSheet();
                          },
                        ),
                      ),
                      const SizedBox(width: 9),
                      Expanded(
                        child: _quickActionTile(
                          ctx: ctx,
                          icon: Icons.support_agent_rounded,
                          label: '客服与工单',
                          onTap: () {
                            Navigator.pop(ctx);
                            _showSupportSheet();
                          },
                        ),
                      ),
                      const SizedBox(width: 9),
                      Expanded(
                        child: _quickActionTile(
                          ctx: ctx,
                          icon: Icons.system_update_rounded,
                          label: '检查更新',
                          onTap: () async {
                            Navigator.pop(ctx);
                            await _checkAndPromptUpdate(silent: false);
                          },
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 14),
                  Text('在线设备 (${_onlineSessions.length})', style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
                  const SizedBox(height: 8),
                  if (_onlineSessions.isEmpty)
                    Card(
                      margin: EdgeInsets.zero,
                      child: const Padding(
                        padding: EdgeInsets.symmetric(vertical: 14, horizontal: 14),
                        child: Row(
                          children: [
                            Icon(Icons.devices_rounded, size: 18, color: Colors.grey),
                            SizedBox(width: 8),
                            Text('当前没有其他设备在线', style: TextStyle(fontSize: 12.5, color: Colors.grey)),
                          ],
                        ),
                      ),
                    )
                  else
                    Card(
                      margin: EdgeInsets.zero,
                      child: Column(
                        children: _onlineSessions.map((s) {
                          final isSelf = s.deviceUid == _deviceUid;
                          return ListTile(
                            dense: true,
                            leading: Icon(
                              s.platform == 'android'
                                  ? Icons.smartphone_rounded
                                  : s.platform == 'windows'
                                      ? Icons.laptop_windows_rounded
                                      : Icons.devices_rounded,
                              size: 20,
                            ),
                            title: Text(isSelf ? '${s.deviceName}（本机）' : s.deviceName, style: const TextStyle(fontSize: 13.5)),
                            trailing: isSelf
                                ? const Text('当前', style: TextStyle(fontSize: 11.5, color: Colors.grey))
                                : TextButton(
                                    onPressed: () async {
                                      await _api.kickDevice(s.deviceUid);
                                      await _refreshCatalog();
                                      setSheetState(() {});
                                      _showSnack('已下线该设备');
                                    },
                                    child: const Text('下线', style: TextStyle(color: Colors.redAccent)),
                                  ),
                          );
                        }).toList(),
                      ),
                    ),
                  if (_debugUnlocked) ...[
                    const Divider(height: 24),
                    const Text('调试选项', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600)),
                    const SizedBox(height: 8),
                    SegmentedButton<String>(
                      segments: const [
                        ButtonSegment(value: 'system_proxy', label: Text('系统代理')),
                        ButtonSegment(value: 'tun', label: Text('虚拟网卡')),
                      ],
                      selected: {_proxyMode},
                      onSelectionChanged: (v) {
                        setSheetState(() => _proxyMode = v.first);
                        setState(() {});
                      },
                    ),
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: urlCtrl,
                            decoration: const InputDecoration(labelText: '服务器地址'),
                          ),
                        ),
                        const SizedBox(width: 8),
                        FilledButton(
                          onPressed: () async {
                            final prefs = await SharedPreferences.getInstance();
                            await prefs.setString('sb_api_base', urlCtrl.text.trim());
                            if (ctx.mounted) Navigator.pop(ctx);
                            await _bootstrapApp();
                          },
                          child: const Text('保存'),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),
                    Container(
                      width: double.infinity,
                      padding: const EdgeInsets.all(8),
                      decoration: BoxDecoration(
                        color: Colors.black.withValues(alpha: 0.25),
                        borderRadius: BorderRadius.circular(8),
                      ),
                      child: Text(
                        _logs.isEmpty ? '暂无日志' : _logs.take(8).join('\n'),
                        style: const TextStyle(fontFamily: 'monospace', fontSize: 11),
                      ),
                    ),
                  ],
                  const SizedBox(height: 12),
                  Center(
                    child: GestureDetector(
                      onTap: () {
                        _versionTapCount++;
                        if (_versionTapCount >= 5 && !_debugUnlocked) {
                          setSheetState(() => _debugUnlocked = true);
                          _showSnack('已开启调试选项');
                        }
                      },
                      child: Text(
                        '飞羽加速 v$_appVersionName',
                        style: TextStyle(
                          fontSize: 11.5,
                          color: Theme.of(context).colorScheme.onSurface.withValues(alpha: 0.4),
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Future<void> _maybeShowPopupAnnouncement() async {
    final popups = _announcements.where((a) => a.popup).toList();
    if (popups.isEmpty || !mounted) return;
    final prefs = await SharedPreferences.getInstance();
    final dismissed = (prefs.getStringList('sb_dismissed_popup_ann_ids') ?? const []).toSet();
    final target = popups.firstWhere(
      (a) => !dismissed.contains('${a.id}'),
      orElse: () => AnnouncementItem(id: 0, title: '', content: '', popup: false, enabled: false),
    );
    if (target.id == 0 || !mounted) return;

    await showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Row(
          children: [
            Container(
              width: 34,
              height: 34,
              decoration: BoxDecoration(
                color: Theme.of(ctx).colorScheme.primary.withValues(alpha: 0.14),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Icon(Icons.campaign_rounded, color: Theme.of(ctx).colorScheme.primary, size: 19),
            ),
            const SizedBox(width: 10),
            Expanded(child: Text(target.title, style: const TextStyle(fontSize: 16))),
          ],
        ),
        content: SingleChildScrollView(
          child: _LinkifiedText(
            text: target.content,
            style: const TextStyle(fontSize: 13.5, height: 1.55),
            linkColor: Theme.of(ctx).colorScheme.primary,
            onTapUrl: _openLinkWithFallback,
          ),
        ),
        actions: [
          TextButton(
            onPressed: () async {
              final next = {...dismissed, '${target.id}'}.toList();
              await prefs.setStringList('sb_dismissed_popup_ann_ids', next);
              if (ctx.mounted) Navigator.pop(ctx);
            },
            child: const Text('不再提示'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('我知道了'),
          ),
        ],
      ),
    );
  }

  void _showAnnouncementsSheet() {
    _api.listAnnouncements().then((list) {
      if (mounted) setState(() => _announcements = list);
    }).catchError((_) {});

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(18, 2, 18, 20),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                _sheetHeader(
                  ctx,
                  icon: Icons.campaign_rounded,
                  title: '系统公告',
                  subtitle: _announcements.isEmpty ? '暂无新消息' : '共 ${_announcements.length} 条通知',
                ),
                const SizedBox(height: 12),
                if (_announcements.isEmpty)
                  const Card(
                    margin: EdgeInsets.zero,
                    child: Padding(
                      padding: EdgeInsets.symmetric(vertical: 26),
                      child: Center(child: Text('暂无最新公告', style: TextStyle(fontSize: 13, color: Colors.grey))),
                    ),
                  )
                else
                  ..._announcements.map(
                    (a) => Card(
                      margin: const EdgeInsets.only(bottom: 10),
                      child: Padding(
                        padding: const EdgeInsets.all(14),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                Expanded(
                                  child: Text(a.title, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
                                ),
                                if (a.popup)
                                  Container(
                                    padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
                                    decoration: BoxDecoration(
                                      color: Colors.amber.withValues(alpha: widget.isDark ? 0.2 : 0.14),
                                      borderRadius: BorderRadius.circular(6),
                                    ),
                                    child: Text(
                                      '重要',
                                      style: TextStyle(
                                        fontSize: 10.5,
                                        fontWeight: FontWeight.w600,
                                        color: widget.isDark ? const Color(0xFFFBBF24) : const Color(0xFFB45309),
                                      ),
                                    ),
                                  ),
                              ],
                            ),
                            const SizedBox(height: 6),
                            _LinkifiedText(
                              text: a.content,
                              style: const TextStyle(fontSize: 13, height: 1.5),
                              linkColor: Theme.of(ctx).colorScheme.primary,
                              onTapUrl: _openLinkWithFallback,
                            ),
                            if (_extractUrls(a.content).isNotEmpty) ...[
                              const SizedBox(height: 4),
                              Wrap(
                                spacing: 10,
                                runSpacing: 4,
                                children: () {
                                  final urls = _extractUrls(a.content);
                                  return urls.map((u) {
                                    final label = urls.length == 1
                                        ? '在浏览器打开'
                                        : (Uri.tryParse(u)?.host ?? '打开链接');
                                    return InkWell(
                                      borderRadius: BorderRadius.circular(6),
                                      onTap: () => _openLinkWithFallback(u),
                                      child: Padding(
                                        padding: const EdgeInsets.symmetric(vertical: 4, horizontal: 2),
                                        child: Row(
                                          mainAxisSize: MainAxisSize.min,
                                          children: [
                                            Icon(Icons.open_in_new_rounded, size: 14, color: Theme.of(ctx).colorScheme.primary),
                                            const SizedBox(width: 4),
                                            Text(
                                              label,
                                              style: TextStyle(
                                                fontSize: 12,
                                                fontWeight: FontWeight.w500,
                                                color: Theme.of(ctx).colorScheme.primary,
                                              ),
                                            ),
                                          ],
                                        ),
                                      ),
                                    );
                                  }).toList();
                                }(),
                              ),
                            ],
                            if (a.createdAt != null) ...[
                              const SizedBox(height: 6),
                              Text(
                                '${a.createdAt!.toLocal()}'.split('.').first,
                                style: const TextStyle(fontSize: 11, color: Colors.grey),
                              ),
                            ],
                          ],
                        ),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  static ({String label, Color color}) _ticketStatusMeta(String raw, {bool isDark = true}) {
    switch (raw) {
      case 'answered':
        return (label: '已回复', color: isDark ? const Color(0xFF34D399) : const Color(0xFF047857));
      case 'closed':
        return (label: '已关闭', color: Colors.grey);
      default:
        return (label: '待处理', color: isDark ? const Color(0xFFFBBF24) : const Color(0xFFB45309));
    }
  }

  void _showTicketDetailSheet(Map<String, dynamic> initialTicket, VoidCallback onUpdated) {
    var ticket = Map<String, dynamic>.from(initialTicket);
    final replyCtrl = TextEditingController();
    var sending = false;

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDetail) {
          final replies = (ticket['replies'] as List<dynamic>? ?? const [])
              .whereType<Map<String, dynamic>>()
              .toList();
          final st = _ticketStatusMeta((ticket['status'] as String?) ?? 'open', isDark: widget.isDark);
          final tid = (ticket['id'] as num?)?.toInt() ?? 0;

          return SafeArea(
            child: Padding(
              padding: EdgeInsets.fromLTRB(18, 2, 18, MediaQuery.of(ctx).viewInsets.bottom + 16),
              child: ConstrainedBox(
                constraints: BoxConstraints(maxHeight: MediaQuery.of(ctx).size.height * 0.72),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    _sheetHeader(
                      ctx,
                      icon: Icons.forum_rounded,
                      title: (ticket['subject'] as String?) ?? '工单详情',
                      subtitle: '${replies.length} 条对话 · ${st.label}',
                    ),
                    const SizedBox(height: 12),
                    Flexible(
                      child: replies.isEmpty
                          ? const Padding(
                              padding: EdgeInsets.symmetric(vertical: 20),
                              child: Center(child: Text('暂无消息记录', style: TextStyle(fontSize: 12.5, color: Colors.grey))),
                            )
                          : ListView.builder(
                              shrinkWrap: true,
                              itemCount: replies.length,
                              itemBuilder: (_, idx) {
                                final r = replies[idx];
                                final isAdmin = (r['is_admin'] as bool?) ?? false;
                                return Align(
                                  alignment: isAdmin ? Alignment.centerLeft : Alignment.centerRight,
                                  child: Container(
                                    margin: const EdgeInsets.only(bottom: 8),
                                    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
                                    constraints: const BoxConstraints(maxWidth: 290),
                                    decoration: BoxDecoration(
                                      color: isAdmin
                                          ? (widget.isDark ? const Color(0xFF142A3D) : const Color(0xFFE0F2FE))
                                          : (widget.isDark ? const Color(0xFF193052) : const Color(0xFFEEF2FF)),
                                      borderRadius: BorderRadius.circular(12),
                                      border: Border.all(
                                        color: isAdmin
                                            ? Theme.of(ctx).colorScheme.primary.withValues(alpha: 0.25)
                                            : Colors.indigo.withValues(alpha: 0.2),
                                      ),
                                    ),
                                    child: Column(
                                      crossAxisAlignment: CrossAxisAlignment.start,
                                      children: [
                                        Text(
                                          isAdmin ? '客服' : '我',
                                          style: TextStyle(
                                            fontSize: 10.5,
                                            fontWeight: FontWeight.w600,
                                            color: isAdmin
                                                ? (widget.isDark ? const Color(0xFF38BDF8) : const Color(0xFF0369A1))
                                                : (widget.isDark ? const Color(0xFFA5B4FC) : const Color(0xFF4338CA)),
                                          ),
                                        ),
                                        const SizedBox(height: 3),
                                        Text((r['message'] as String?) ?? '', style: const TextStyle(fontSize: 13)),
                                      ],
                                    ),
                                  ),
                                );
                              },
                            ),
                    ),
                    const SizedBox(height: 10),
                    Row(
                      children: [
                        Expanded(
                          child: TextField(
                            controller: replyCtrl,
                            decoration: const InputDecoration(
                              hintText: '继续补充或回复...',
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        FilledButton(
                          onPressed: sending || tid == 0
                              ? null
                              : () async {
                                  final msg = replyCtrl.text.trim();
                                  if (msg.isEmpty) return;
                                  setDetail(() => sending = true);
                                  try {
                                    final created = await _api.replyTicket(ticketId: tid, message: msg);
                                    replyCtrl.clear();
                                    setDetail(() {
                                      final updatedReplies = [...replies, created];
                                      ticket['replies'] = updatedReplies;
                                      ticket['status'] = 'open';
                                    });
                                    onUpdated();
                                    _showSnack('回复已发送');
                                  } catch (e) {
                                    _showSnack(e.toString().replaceFirst('Exception: ', ''));
                                  } finally {
                                    if (ctx.mounted) setDetail(() => sending = false);
                                  }
                                },
                          child: Text(sending ? '发送中' : '发送'),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  void _showSupportSheet() {
    final subjCtrl = TextEditingController();
    final msgCtrl = TextEditingController();
    var category = 'connection';
    Future<List<Map<String, dynamic>>> futureTickets = _api.listMyTickets();

    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) => SafeArea(
          child: Padding(
            padding: EdgeInsets.fromLTRB(18, 2, 18, MediaQuery.of(ctx).viewInsets.bottom + 20),
            child: SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  _sheetHeader(
                    ctx,
                    icon: Icons.support_agent_rounded,
                    title: '联系客服',
                    subtitle: '提交工单或直接加入 Telegram 群',
                    trailing: TextButton.icon(
                      onPressed: () async {
                        final ok = await _openExternalUrl('https://t.me/+g_z0-MwpD6M2YTRl');
                        if (!ok) _showSnack('无法打开链接，请手动访问官网');
                      },
                      icon: const Icon(Icons.send_rounded, size: 14),
                      label: const Text('TG 群', style: TextStyle(fontSize: 12)),
                    ),
                  ),
                  const SizedBox(height: 10),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: const [
                      ('connection', '连接问题'),
                      ('payment', '套餐支付'),
                      ('account', '账号问题'),
                      ('other', '其他'),
                    ].map((entry) {
                      final active = category == entry.$1;
                      return ChoiceChip(
                        label: Text(entry.$2, style: const TextStyle(fontSize: 12)),
                        selected: active,
                        onSelected: (_) => setSheet(() => category = entry.$1),
                        visualDensity: VisualDensity.compact,
                      );
                    }).toList(),
                  ),
                  const SizedBox(height: 8),
                  TextField(
                    controller: subjCtrl,
                    decoration: const InputDecoration(labelText: '遇到什么问题'),
                  ),
                  const SizedBox(height: 8),
                  TextField(
                    controller: msgCtrl,
                    maxLines: 2,
                    decoration: const InputDecoration(labelText: '补充说明'),
                  ),
                  const SizedBox(height: 10),
                  SizedBox(
                    width: double.infinity,
                    child: FilledButton(
                      onPressed: () async {
                        if (subjCtrl.text.trim().isEmpty || msgCtrl.text.trim().isEmpty) return;
                        try {
                          await _api.createTicket(
                            subject: subjCtrl.text.trim(),
                            message: msgCtrl.text.trim(),
                            category: category,
                          );
                          subjCtrl.clear();
                          msgCtrl.clear();
                          setSheet(() {
                            futureTickets = _api.listMyTickets();
                          });
                          _showSnack('已提交，客服会尽快回复');
                        } catch (_) {
                          _showSnack('提交失败，请稍后重试');
                        }
                      },
                      child: const Text('提交工单'),
                    ),
                  ),
                  const Divider(height: 22),
                  const Text('我的工单（点击查看完整对话并回复）', style: TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
                  const SizedBox(height: 6),
                  FutureBuilder<List<Map<String, dynamic>>>(
                    future: futureTickets,
                    builder: (_, snap) {
                      if (snap.connectionState == ConnectionState.waiting) {
                        return const Padding(
                          padding: EdgeInsets.symmetric(vertical: 12),
                          child: Center(child: CircularProgressIndicator(strokeWidth: 2)),
                        );
                      }
                      final list = snap.data ?? const [];
                      if (list.isEmpty) {
                        return const Card(
                          margin: EdgeInsets.zero,
                          child: Padding(
                            padding: EdgeInsets.symmetric(vertical: 16),
                            child: Center(child: Text('暂无提交记录', style: TextStyle(fontSize: 12.5, color: Colors.grey))),
                          ),
                        );
                      }
                      return Column(
                        children: list.map((t) {
                          final replies = (t['replies'] as List<dynamic>? ?? const []);
                          final latest = replies.isNotEmpty
                              ? (replies.last as Map<String, dynamic>)['message'] as String? ?? ''
                              : '';
                          final st = _ticketStatusMeta((t['status'] as String?) ?? 'open', isDark: widget.isDark);
                          return Card(
                            margin: const EdgeInsets.only(bottom: 8),
                            child: ListTile(
                              dense: true,
                              onTap: () => _showTicketDetailSheet(t, () {
                                setSheet(() {
                                  futureTickets = _api.listMyTickets();
                                });
                              }),
                              title: Row(
                                children: [
                                  Expanded(
                                    child: Text(
                                      '${t['subject']}',
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                    ),
                                  ),
                                  const SizedBox(width: 6),
                                  Text(st.label, style: TextStyle(fontSize: 11, color: st.color)),
                                ],
                              ),
                              subtitle: Text(
                                latest.isEmpty ? '点击查看详情' : '${replies.length} 条消息 · $latest',
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                              ),
                              trailing: const Icon(Icons.chevron_right_rounded, size: 18),
                            ),
                          );
                        }).toList(),
                      );
                    },
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  void _showDeviceLimitDialog(DeviceLimitConflictException conflict) {
    showDialog<void>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Row(
          children: [
            Container(
              width: 34,
              height: 34,
              decoration: BoxDecoration(
                color: Colors.amber.withValues(alpha: 0.16),
                borderRadius: BorderRadius.circular(10),
              ),
              child: const Icon(Icons.devices_other_rounded, color: Colors.amber, size: 19),
            ),
            const SizedBox(width: 10),
            Expanded(child: Text('已达到 ${conflict.maxDevices} 台设备上限')),
          ],
        ),
        content: SizedBox(
          width: 340,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Align(
                alignment: Alignment.centerLeft,
                child: Text('点一下把不用的设备下线，即可马上连接：', style: TextStyle(fontSize: 13)),
              ),
              const SizedBox(height: 12),
              ...conflict.onlineSessions.map(
                (s) => Card(
                  margin: const EdgeInsets.only(bottom: 8),
                  child: ListTile(
                    dense: true,
                    leading: const Icon(Icons.devices_rounded, size: 19),
                    title: Text(s.deviceName, style: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w500)),
                    trailing: FilledButton.tonal(
                      onPressed: () async {
                        await _api.kickDevice(s.deviceUid);
                        if (ctx.mounted) Navigator.pop(ctx);
                        await _connect();
                      },
                      child: const Text('下线并连接'),
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('取消')),
        ],
      ),
    );
  }

  static List<String> _extractUrls(String text) => _LinkifiedText.extractUrls(text);

  Future<void> _openLinkWithFallback(String rawUrl) async {
    final trimmed = rawUrl.trim();
    final uri = Uri.tryParse(trimmed);
    if (uri == null || (uri.scheme != 'http' && uri.scheme != 'https')) {
      _showSnack('链接格式无效');
      return;
    }
    final ok = await _openExternalUrl(trimmed);
    if (!ok) {
      await Clipboard.setData(ClipboardData(text: trimmed));
      _showSnack('已复制链接，请在浏览器中打开');
    }
  }

  void _showSnack(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
  }
}

class _LinkifiedText extends StatefulWidget {
  final String text;
  final TextStyle style;
  final Color linkColor;
  final ValueChanged<String> onTapUrl;

  const _LinkifiedText({
    required this.text,
    required this.style,
    required this.linkColor,
    required this.onTapUrl,
  });

  static final RegExp _urlRegex = RegExp(
    r'https?://[^\s<>()（）【】\[\]]+',
    caseSensitive: false,
  );
  static const String _trailingPunctuation = '.,;!?。，；！？、\'"”’》」';

  static String _trimTrailingPunctuation(String url) {
    var out = url;
    while (out.isNotEmpty && _trailingPunctuation.contains(out[out.length - 1])) {
      out = out.substring(0, out.length - 1);
    }
    return out;
  }

  static List<String> extractUrls(String text) {
    final seen = <String>{};
    final out = <String>[];
    for (final m in _urlRegex.allMatches(text)) {
      final url = _trimTrailingPunctuation(m.group(0) ?? '');
      if (url.isNotEmpty && seen.add(url)) {
        out.add(url);
      }
    }
    return out;
  }

  @override
  State<_LinkifiedText> createState() => _LinkifiedTextState();
}

class _LinkifiedTextState extends State<_LinkifiedText> {
  final List<TapGestureRecognizer> _recognizers = [];

  @override
  void didUpdateWidget(covariant _LinkifiedText oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.text != widget.text) {
      _clearRecognizers();
    }
  }

  void _clearRecognizers() {
    for (final r in _recognizers) {
      r.dispose();
    }
    _recognizers.clear();
  }

  @override
  void dispose() {
    _clearRecognizers();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    _clearRecognizers();
    final spans = <InlineSpan>[];
    final linkStyle = widget.style.copyWith(
      color: widget.linkColor,
      decoration: TextDecoration.underline,
      decorationColor: widget.linkColor,
      fontWeight: FontWeight.w500,
    );

    var cursor = 0;
    for (final m in _LinkifiedText._urlRegex.allMatches(widget.text)) {
      if (m.start > cursor) {
        spans.add(TextSpan(text: widget.text.substring(cursor, m.start), style: widget.style));
      }
      final raw = m.group(0) ?? '';
      final url = _LinkifiedText._trimTrailingPunctuation(raw);
      final suffix = raw.substring(url.length);
      if (url.isNotEmpty) {
        final rec = TapGestureRecognizer()..onTap = () => widget.onTapUrl(url);
        _recognizers.add(rec);
        spans.add(TextSpan(text: url, style: linkStyle, recognizer: rec));
      }
      if (suffix.isNotEmpty) {
        spans.add(TextSpan(text: suffix, style: widget.style));
      }
      cursor = m.end;
    }
    if (cursor < widget.text.length) {
      spans.add(TextSpan(text: widget.text.substring(cursor), style: widget.style));
    }

    return Text.rich(TextSpan(children: spans), style: widget.style);
  }
}
