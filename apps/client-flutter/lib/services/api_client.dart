import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;
import 'package:http/io_client.dart';

import '../models/vpn_models.dart';

const MethodChannel _iosHttpChannel = MethodChannel('com.swiftbird.vpn/native');

http.Client createDirectHttpClient() {
  final inner = HttpClient();
  inner.findProxy = (_) => 'DIRECT';
  inner.connectionTimeout = const Duration(seconds: 8);
  return IOClient(inner);
}

class ApiException implements Exception {
  final int statusCode;
  final String message;
  final String? debugDetail;

  const ApiException(this.message, {this.statusCode = 0, this.debugDetail});

  @override
  String toString() => message;
}

class SessionKickedException extends ApiException {
  const SessionKickedException([super.message = '该账号已在其他设备登录，当前登录已下线'])
      : super(statusCode: 401);
}

class PaymentMethodItem {
  final String channel;
  final String name;
  final List<String> modes;
  final bool supportsQr;
  final bool supportsApp;

  const PaymentMethodItem({
    required this.channel,
    required this.name,
    required this.modes,
    required this.supportsQr,
    required this.supportsApp,
  });

  factory PaymentMethodItem.fromJson(Map<String, dynamic> json) {
    final rawModes = (json['modes'] as List<dynamic>? ?? const []).map((e) => e.toString()).toList();
    return PaymentMethodItem(
      channel: (json['channel'] as String?) ?? '',
      name: (json['name'] as String?) ?? '',
      modes: rawModes,
      supportsQr: (json['supports_qr'] as bool?) ?? rawModes.contains('qr'),
      supportsApp: (json['supports_app'] as bool?) ?? (rawModes.contains('app') || rawModes.contains('h5')),
    );
  }
}

/// Control Plane HTTP client with automatic multi-endpoint API failover.
class SwiftBirdApiClient {
  List<String> endpoints;
  int _activeIndex = 0;
  String? token;
  final http.Client _httpClient = createDirectHttpClient();
  String? signingPubKey;
  bool emailCodeEnabled = false;
  bool passwordResetEnabled = false;
  void Function(String message)? onSessionKicked;
  List<AnnouncementItem> announcements = const [];
  List<PaymentMethodItem> paymentMethods = const [];

  SwiftBirdApiClient({
    required List<String> endpoints,
    this.token,
  }) : endpoints = endpoints
            .map((e) => e.replaceAll(RegExp(r'/+$'), ''))
            .where((e) => e.isNotEmpty && !e.contains('.example'))
            .toList();

  String get currentEndpoint => endpoints[_activeIndex % endpoints.length];

  Future<Map<String, dynamic>> _request(
    String method,
    String path, {
    Map<String, dynamic>? body,
  }) async {
    Exception? lastErr;
    final maxRetries = method == 'GET' ? 2 : 1;

    for (var retry = 0; retry < maxRetries; retry++) {
      for (var attempt = 0; attempt < endpoints.length; attempt++) {
        final idx = (_activeIndex + attempt) % endpoints.length;
        final uri = Uri.parse('${endpoints[idx]}$path');
        final headers = <String, String>{
          'Content-Type': 'application/json',
          if (token != null && token!.isNotEmpty) 'Authorization': 'Bearer $token',
        };

        try {
          late int statusCode;
          late String respBody;
          if (Platform.isIOS) {
            try {
              final res = await _iosHttpChannel
                  .invokeMapMethod<String, dynamic>('httpRequest', {
                'method': method,
                'url': uri.toString(),
                'headers': headers,
                if (body != null) 'body': jsonEncode(body),
              }).timeout(const Duration(seconds: 14));
              statusCode = (res?['status_code'] as num?)?.toInt() ?? 0;
              respBody = (res?['body'] as String?) ?? '';
            } on MissingPluginException {
              final resp = await _sendDartHttp(method, uri, headers, body);
              statusCode = resp.statusCode;
              respBody = resp.body;
            } on PlatformException catch (pe) {
              throw Exception('${pe.code}: ${pe.message ?? 'URLSession error'}');
            }
          } else {
            final resp = await _sendDartHttp(method, uri, headers, body);
            statusCode = resp.statusCode;
            respBody = resp.body;
          }

          _activeIndex = idx;
          final data = respBody.isEmpty
              ? <String, dynamic>{}
              : jsonDecode(respBody) as Map<String, dynamic>;

          if (statusCode == 401 && data['code'] == 'SESSION_KICKED') {
            final msg = (data['error'] as String?) ?? '该账号已在其他设备登录，当前登录已下线';
            onSessionKicked?.call(msg);
            throw SessionKickedException(msg);
          }

          if (statusCode == 409 && data['code'] == 'DEVICE_LIMIT_EXCEEDED') {
            final list = (data['online_sessions'] as List<dynamic>? ?? const [])
                .map((e) => OnlineSessionInfo.fromJson(e as Map<String, dynamic>))
                .toList();
            throw DeviceLimitConflictException(
              maxDevices: (data['max_devices'] as num?)?.toInt() ?? 2,
              onlineSessions: list,
              message: (data['error'] as String?) ?? '同时在线设备数已达上限',
            );
          }

          if (statusCode < 200 || statusCode >= 300) {
            final serverMsg = (data['error'] as String?)?.trim() ?? '';
            final msg = serverMsg.isNotEmpty
                ? _localizeServerError(serverMsg)
                : '请求失败 (HTTP $statusCode)';
            if (statusCode >= 500) {
              lastErr = ApiException(msg, statusCode: statusCode);
              continue;
            }
            throw ApiException(msg, statusCode: statusCode);
          }
          return data;
        } on DeviceLimitConflictException {
          rethrow;
        } on ApiException {
          rethrow;
        } on Exception catch (e) {
          lastErr = ApiException('网络连接失败，请稍后重试', debugDetail: e.toString());
        }
      }
      if (retry + 1 < maxRetries) {
        await Future.delayed(const Duration(milliseconds: 500));
      }
    }
    throw lastErr ?? const ApiException('网络连接失败，请稍后重试');
  }

  Future<http.Response> _sendDartHttp(
    String method,
    Uri uri,
    Map<String, String> headers,
    Map<String, dynamic>? body,
  ) {
    switch (method) {
      case 'GET':
        return _httpClient.get(uri, headers: headers).timeout(const Duration(seconds: 10));
      case 'POST':
        return _httpClient
            .post(uri, headers: headers, body: body == null ? null : jsonEncode(body))
            .timeout(const Duration(seconds: 10));
      case 'DELETE':
        return _httpClient.delete(uri, headers: headers).timeout(const Duration(seconds: 10));
      default:
        throw UnsupportedError('Unsupported HTTP method: $method');
    }
  }

  static String _localizeServerError(String raw) {
    switch (raw) {
      case 'invalid email or password (min 6 chars)':
        return '请输入有效邮箱且密码至少 6 位';
      case 'email already registered':
        return '该邮箱已注册，请直接登录';
      case 'email already in use':
        return '该邮箱已被其他账号使用';
      case 'invalid email or password':
        return '邮箱或密码错误';
      case 'account disabled':
        return '该账号已被停用';
      case 'invalid device_uid':
        return '设备标识无效';
      default:
        return raw;
    }
  }

  Future<Map<String, dynamic>> bootstrap() async {
    final data = await _request('GET', '/api/v1/bootstrap');
    signingPubKey = data['config_signing_pub_key'] as String?;
    emailCodeEnabled = (data['email_code_enabled'] as bool?) ?? false;
    passwordResetEnabled = (data['password_reset_enabled'] as bool?) ?? false;
    announcements = (data['announcements'] as List<dynamic>? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(AnnouncementItem.fromJson)
        .where((a) => a.enabled && a.title.isNotEmpty)
        .toList();
    paymentMethods = (data['payment_methods'] as List<dynamic>? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(PaymentMethodItem.fromJson)
        .where((m) => m.channel.isNotEmpty)
        .toList();
    return data;
  }

  Future<int> sendEmailCode(String email) async {
    final data = await _request('POST', '/api/v1/auth/email/send-code', body: {
      'email': email,
    });
    return (data['cooldown_seconds'] as num?)?.toInt() ?? 60;
  }

  Future<int> sendPasswordResetCode(String email) async {
    final data = await _request('POST', '/api/v1/auth/password/send-code', body: {
      'email': email,
    });
    return (data['cooldown_seconds'] as num?)?.toInt() ?? 60;
  }

  Future<void> resetPassword({
    required String email,
    required String code,
    required String newPassword,
  }) async {
    await _request('POST', '/api/v1/auth/password/reset', body: {
      'email': email,
      'code': code,
      'new_password': newPassword,
    });
  }

  /// Unified bind/login/register flow controlled by the backend.
  Future<({String token, UserProfile user, String action})> unifiedEmailAuth({
    required String email,
    required String mode, // 'password' | 'code'
    String password = '',
    String code = '',
    String inviteCode = '',
    required String deviceUid,
    required String platform,
    required String deviceName,
  }) async {
    final data = await _request('POST', '/api/v1/auth/email', body: {
      'email': email,
      'mode': mode,
      if (password.isNotEmpty) 'password': password,
      if (code.isNotEmpty) 'code': code,
      if (inviteCode.isNotEmpty) 'invite_code': inviteCode,
      'device_uid': deviceUid,
      'platform': platform,
      'device_name': deviceName,
    });
    token = data['token'] as String;
    return (
      token: token!,
      user: UserProfile.fromJson(data['user'] as Map<String, dynamic>),
      action: (data['action'] as String?) ?? 'login',
    );
  }

  Future<({String token, UserProfile user, bool isNew})> guestAuth({
    required String deviceUid,
    required String platform,
    required String deviceName,
  }) async {
    final data = await _request('POST', '/api/v1/auth/guest', body: {
      'device_uid': deviceUid,
      'platform': platform,
      'device_name': deviceName,
      'app_version': '1.0.0',
    });
    token = data['token'] as String;
    return (
      token: token!,
      user: UserProfile.fromJson(data['user'] as Map<String, dynamic>),
      isNew: (data['is_new'] as bool?) ?? false,
    );
  }

  Future<({String token, UserProfile user})> registerEmail({
    required String email,
    required String password,
    String inviteCode = '',
    required String deviceUid,
    required String platform,
    required String deviceName,
  }) async {
    final data = await _request('POST', '/api/v1/auth/register', body: {
      'email': email,
      'password': password,
      'invite_code': inviteCode,
      'device_uid': deviceUid,
      'platform': platform,
      'device_name': deviceName,
    });
    token = data['token'] as String;
    return (
      token: token!,
      user: UserProfile.fromJson(data['user'] as Map<String, dynamic>),
    );
  }

  Future<({String token, UserProfile user})> loginEmail({
    required String email,
    required String password,
    required String deviceUid,
    required String platform,
    required String deviceName,
  }) async {
    final data = await _request('POST', '/api/v1/auth/login', body: {
      'email': email,
      'password': password,
      'device_uid': deviceUid,
      'platform': platform,
      'device_name': deviceName,
    });
    token = data['token'] as String;
    return (
      token: token!,
      user: UserProfile.fromJson(data['user'] as Map<String, dynamic>),
    );
  }

  Future<UserProfile> bindEmail({
    required String email,
    required String password,
    String inviteCode = '',
  }) async {
    final data = await _request('POST', '/api/v1/auth/bind-email', body: {
      'email': email,
      'password': password,
      'invite_code': inviteCode,
    });
    return UserProfile.fromJson(data['user'] as Map<String, dynamic>);
  }

  Future<({UserProfile user, List<OnlineSessionInfo> onlineSessions})> getMe() async {
    final data = await _request('GET', '/api/v1/me');
    final sessions = (data['online_sessions'] as List<dynamic>? ?? const [])
        .map((e) => OnlineSessionInfo.fromJson(e as Map<String, dynamic>))
        .toList();
    return (
      user: UserProfile.fromJson(data['user'] as Map<String, dynamic>),
      onlineSessions: sessions,
    );
  }

  Future<List<PublicNode>> listNodes({String scene = ''}) async {
    final query = scene.isEmpty ? '' : '?scene=$scene';
    final data = await _request('GET', '/api/v1/nodes$query');
    return (data['nodes'] as List<dynamic>? ?? const [])
        .map((e) => PublicNode.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  Future<List<PlanItem>> listPlans() async {
    final data = await _request('GET', '/api/v1/plans');
    return (data['plans'] as List<dynamic>? ?? const [])
        .map((e) => PlanItem.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  Future<SubscriptionInfo> redeemCode(String code) async {
    final data = await _request('POST', '/api/v1/redeem', body: {'code': code});
    return SubscriptionInfo.fromJson(data['subscription'] as Map<String, dynamic>);
  }

  Future<Map<String, dynamic>> validateCoupon(String code, int planId) async {
    return _request('POST', '/api/v1/coupons/validate', body: {
      'code': code,
      'plan_id': planId,
    });
  }

  Future<({String orderNo, Map<String, dynamic> checkout})> createOrder({
    required int planId,
    required String channel,
    String payMode = '',
    String couponCode = '',
  }) async {
    final data = await _request('POST', '/api/v1/orders', body: {
      'plan_id': planId,
      'channel': channel,
      if (payMode.isNotEmpty) 'pay_mode': payMode,
      if (couponCode.isNotEmpty) 'coupon_code': couponCode,
    });
    final order = data['order'] as Map<String, dynamic>? ?? const {};
    final checkout = data['checkout'] as Map<String, dynamic>? ?? const {};
    return (orderNo: (order['order_no'] as String?) ?? '', checkout: checkout);
  }

  Future<bool> isOrderPaid(String orderNo) async {
    final data = await _request('GET', '/api/v1/orders/${Uri.encodeComponent(orderNo)}');
    return (data['paid'] as bool?) ?? false;
  }

  Future<SubscriptionInfo> sandboxPurchasePlan(int planId, {String couponCode = ''}) async {
    final orderData = await _request('POST', '/api/v1/orders', body: {
      'plan_id': planId,
      'channel': 'sandbox',
      if (couponCode.isNotEmpty) 'coupon_code': couponCode,
    });
    final orderNo = (orderData['order'] as Map<String, dynamic>)['order_no'] as String;
    final paid = await _request('POST', '/api/v1/orders/$orderNo/sandbox-pay');
    return SubscriptionInfo.fromJson(paid['subscription'] as Map<String, dynamic>);
  }

  Future<AcquireConnectionResult> acquireConnection({
    required String nodeUid,
    required String sceneTag,
    required String routingMode,
    required String proxyMode,
    required String deviceUid,
    required String deviceName,
    required String platform,
    required String clientEphemeralPub,
  }) async {
    final data = await _request('POST', '/api/v1/connect/acquire', body: {
      'node_uid': nodeUid,
      'scene_tag': sceneTag,
      'routing_mode': routingMode,
      'proxy_mode': proxyMode,
      'device_uid': deviceUid,
      'device_name': deviceName,
      'platform': platform,
      'client_ephemeral_pub': clientEphemeralPub,
      'local_mixed_port': 17890,
    });
    return AcquireConnectionResult.fromJson(data);
  }

  Future<bool> heartbeat({required String deviceUid, required String sessionId}) async {
    final data = await _request('POST', '/api/v1/connect/heartbeat', body: {
      'device_uid': deviceUid,
      'session_id': sessionId,
    });
    return (data['alive'] as bool?) ?? false;
  }

  Future<void> disconnect(String deviceUid) async {
    await _request('POST', '/api/v1/connect/disconnect', body: {'device_uid': deviceUid});
  }

  Future<void> kickDevice(String deviceUid) async {
    await _request('DELETE', '/api/v1/devices/$deviceUid');
  }

  Future<Map<String, dynamic>> fetchFailoverManifest() async {
    return _request('GET', '/api/v1/failover-manifest');
  }

  Future<Map<String, dynamic>> checkLatestRelease(
    String platform,
    int currentCode, {
    String arch = '',
  }) async {
    final cleanArch = arch.trim();
    final archQuery = cleanArch.isEmpty ? '' : '&arch=${Uri.encodeQueryComponent(cleanArch)}';
    return _request('GET', '/api/v1/releases/latest?platform=$platform&current_code=$currentCode$archQuery');
  }

  Future<List<AnnouncementItem>> listAnnouncements() async {
    final data = await _request('GET', '/api/v1/announcements');
    final items = (data['announcements'] as List<dynamic>? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(AnnouncementItem.fromJson)
        .where((a) => a.enabled && a.title.isNotEmpty)
        .toList();
    announcements = items;
    return items;
  }

  Future<List<Map<String, dynamic>>> listMyTickets() async {
    final data = await _request('GET', '/api/v1/tickets');
    return (data['tickets'] as List<dynamic>? ?? const [])
        .map((e) => e as Map<String, dynamic>)
        .toList();
  }

  Future<Map<String, dynamic>> createTicket({
    required String subject,
    required String message,
    String category = 'connection',
  }) async {
    final data = await _request('POST', '/api/v1/tickets', body: {
      'subject': subject,
      'category': category,
      'message': message,
    });
    return data['ticket'] as Map<String, dynamic>;
  }

  Future<Map<String, dynamic>> replyTicket({
    required int ticketId,
    required String message,
  }) async {
    final data = await _request('POST', '/api/v1/tickets/$ticketId/replies', body: {
      'message': message,
    });
    return (data['reply'] as Map<String, dynamic>?) ?? const {};
  }
}
