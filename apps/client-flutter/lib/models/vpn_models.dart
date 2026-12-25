class SubscriptionInfo {
  final int id;
  final String planName;
  final int maxDevices;
  final int trafficQuotaBytes;
  final int trafficUsedBytes;
  final DateTime expireAt;
  final String status;

  SubscriptionInfo({
    required this.id,
    required this.planName,
    required this.maxDevices,
    required this.trafficQuotaBytes,
    required this.trafficUsedBytes,
    required this.expireAt,
    required this.status,
  });

  factory SubscriptionInfo.fromJson(Map<String, dynamic> j) => SubscriptionInfo(
        id: (j['id'] as num?)?.toInt() ?? 0,
        planName: (j['plan_name'] as String?) ?? '体验版',
        maxDevices: (j['max_devices'] as num?)?.toInt() ?? 2,
        trafficQuotaBytes: (j['traffic_quota_bytes'] as num?)?.toInt() ?? 0,
        trafficUsedBytes: (j['traffic_used_bytes'] as num?)?.toInt() ?? 0,
        expireAt: DateTime.tryParse((j['expire_at'] as String?) ?? '') ??
            DateTime.now().toUtc(),
        status: (j['status'] as String?) ?? 'expired',
      );

  bool get isTrialTrafficMode => status == 'trial' && trafficQuotaBytes > 0;

  int get remainingTrafficBytes =>
      trafficQuotaBytes <= 0 ? 0 : (trafficQuotaBytes - trafficUsedBytes).clamp(0, trafficQuotaBytes);

  bool get isTrafficExhausted =>
      trafficQuotaBytes > 0 && trafficUsedBytes >= trafficQuotaBytes;

  bool get isActive {
    if (isTrialTrafficMode) {
      return !isTrafficExhausted;
    }
    return (status == 'active' || status == 'trial') &&
        expireAt.isAfter(DateTime.now().toUtc()) &&
        !isTrafficExhausted;
  }

  double get usageRatio =>
      trafficQuotaBytes <= 0 ? 0 : (trafficUsedBytes / trafficQuotaBytes).clamp(0.0, 1.0);
}

class UserProfile {
  final int id;
  final String? email;
  final String? guestDeviceId;
  final String inviteCode;
  final String role;
  final SubscriptionInfo? subscription;

  UserProfile({
    required this.id,
    this.email,
    this.guestDeviceId,
    required this.inviteCode,
    required this.role,
    this.subscription,
  });

  factory UserProfile.fromJson(Map<String, dynamic> j) => UserProfile(
        id: (j['id'] as num).toInt(),
        email: j['email'] as String?,
        guestDeviceId: j['guest_device_id'] as String?,
        inviteCode: (j['invite_code'] as String?) ?? '',
        role: (j['role'] as String?) ?? 'user',
        subscription: j['subscription'] is Map<String, dynamic>
            ? SubscriptionInfo.fromJson(j['subscription'] as Map<String, dynamic>)
            : null,
      );

  bool get isGuest => email == null || email!.isEmpty;
}

class PublicNode {
  final int id;
  final String nodeUid;
  final String groupName;
  final String name;
  final String countryCode;
  final String region;
  final List<String> sceneTags;
  final String probeHost;
  final int probePort;
  final double trafficMultiplier;
  final int healthScore;
  final int loadPercent;
  final String status;

  PublicNode({
    required this.id,
    required this.nodeUid,
    required this.groupName,
    required this.name,
    required this.countryCode,
    required this.region,
    required this.sceneTags,
    required this.probeHost,
    required this.probePort,
    required this.trafficMultiplier,
    required this.healthScore,
    required this.loadPercent,
    required this.status,
  });

  factory PublicNode.fromJson(Map<String, dynamic> j) => PublicNode(
        id: (j['id'] as num).toInt(),
        nodeUid: (j['node_uid'] as String?) ?? '',
        groupName: (j['group_name'] as String?) ?? '',
        name: (j['name'] as String?) ?? '',
        countryCode: (j['country_code'] as String?) ?? 'HK',
        region: (j['region'] as String?) ?? '',
        sceneTags: (j['scene_tags'] as List<dynamic>? ?? const [])
            .map((e) => e.toString())
            .toList(),
        probeHost: (j['probe_host'] as String?) ?? '',
        probePort: (j['probe_port'] as num?)?.toInt() ?? 443,
        trafficMultiplier: (j['traffic_multiplier'] as num?)?.toDouble() ?? 1.0,
        healthScore: (j['health_score'] as num?)?.toInt() ?? 90,
        loadPercent: (j['load_percent'] as num?)?.toInt() ?? 0,
        status: (j['status'] as String?) ?? 'online',
      );
}

class PlanItem {
  final int id;
  final String code;
  final String name;
  final String description;
  final int durationDays;
  final int maxDevices;
  final int monthlyTrafficBytes;
  final int priceCents;
  final String currency;

  PlanItem({
    required this.id,
    required this.code,
    required this.name,
    required this.description,
    required this.durationDays,
    required this.maxDevices,
    required this.monthlyTrafficBytes,
    required this.priceCents,
    required this.currency,
  });

  factory PlanItem.fromJson(Map<String, dynamic> j) => PlanItem(
        id: (j['id'] as num).toInt(),
        code: (j['code'] as String?) ?? '',
        name: (j['name'] as String?) ?? '',
        description: (j['description'] as String?) ?? '',
        durationDays: (j['duration_days'] as num?)?.toInt() ?? 30,
        maxDevices: (j['max_devices'] as num?)?.toInt() ?? 3,
        monthlyTrafficBytes: (j['monthly_traffic_bytes'] as num?)?.toInt() ?? 0,
        priceCents: (j['price_cents'] as num?)?.toInt() ?? 0,
        currency: (j['currency'] as String?) ?? 'CNY',
      );
}

class OnlineSessionInfo {
  final String sessionId;
  final String deviceUid;
  final String deviceName;
  final String platform;
  final String nodeUid;
  final String clientIp;

  OnlineSessionInfo({
    required this.sessionId,
    required this.deviceUid,
    required this.deviceName,
    required this.platform,
    required this.nodeUid,
    required this.clientIp,
  });

  factory OnlineSessionInfo.fromJson(Map<String, dynamic> j) =>
      OnlineSessionInfo(
        sessionId: (j['session_id'] as String?) ?? '',
        deviceUid: (j['device_uid'] as String?) ?? '',
        deviceName: (j['device_name'] as String?) ?? '',
        platform: (j['platform'] as String?) ?? '',
        nodeUid: (j['node_uid'] as String?) ?? '',
        clientIp: (j['client_ip'] as String?) ?? '',
      );
}

class ConfigEnvelope {
  final String algorithm;
  final String serverEphemeralPub;
  final String nonce;
  final String ciphertext;
  final int issuedAt;
  final int expiresAt;
  final String signature;
  final String signingPubKey;

  ConfigEnvelope({
    required this.algorithm,
    required this.serverEphemeralPub,
    required this.nonce,
    required this.ciphertext,
    required this.issuedAt,
    required this.expiresAt,
    required this.signature,
    required this.signingPubKey,
  });

  factory ConfigEnvelope.fromJson(Map<String, dynamic> j) => ConfigEnvelope(
        algorithm: (j['algorithm'] as String?) ?? '',
        serverEphemeralPub: (j['server_ephemeral_pub'] as String?) ?? '',
        nonce: (j['nonce'] as String?) ?? '',
        ciphertext: (j['ciphertext'] as String?) ?? '',
        issuedAt: (j['issued_at'] as num).toInt(),
        expiresAt: (j['expires_at'] as num).toInt(),
        signature: (j['signature'] as String?) ?? '',
        signingPubKey: (j['signing_pub_key'] as String?) ?? '',
      );

  Map<String, dynamic> toJson() => {
        'algorithm': algorithm,
        'server_ephemeral_pub': serverEphemeralPub,
        'nonce': nonce,
        'ciphertext': ciphertext,
        'issued_at': issuedAt,
        'expires_at': expiresAt,
        'signature': signature,
        'signing_pub_key': signingPubKey,
      };
}

class AcquireConnectionResult {
  final String sessionId;
  final PublicNode node;
  final String routingMode;
  final String proxyMode;
  final ConfigEnvelope envelope;
  final int heartbeatIntervalS;

  AcquireConnectionResult({
    required this.sessionId,
    required this.node,
    required this.routingMode,
    required this.proxyMode,
    required this.envelope,
    required this.heartbeatIntervalS,
  });

  factory AcquireConnectionResult.fromJson(Map<String, dynamic> j) =>
      AcquireConnectionResult(
        sessionId: (j['session_id'] as String?) ?? '',
        node: PublicNode.fromJson(j['node'] as Map<String, dynamic>),
        routingMode: (j['routing_mode'] as String?) ?? 'smart',
        proxyMode: (j['proxy_mode'] as String?) ?? 'system_proxy',
        envelope: ConfigEnvelope.fromJson(j['envelope'] as Map<String, dynamic>),
        heartbeatIntervalS: (j['heartbeat_interval_s'] as num?)?.toInt() ?? 60,
      );
}

class DeviceLimitConflictException implements Exception {
  final int maxDevices;
  final List<OnlineSessionInfo> onlineSessions;
  final String message;

  DeviceLimitConflictException({
    required this.maxDevices,
    required this.onlineSessions,
    required this.message,
  });

  @override
  String toString() => message;
}

class AnnouncementItem {
  final int id;
  final String title;
  final String content;
  final bool popup;
  final bool enabled;
  final DateTime? createdAt;

  AnnouncementItem({
    required this.id,
    required this.title,
    required this.content,
    required this.popup,
    required this.enabled,
    this.createdAt,
  });

  factory AnnouncementItem.fromJson(Map<String, dynamic> j) => AnnouncementItem(
        id: (j['id'] as num?)?.toInt() ?? 0,
        title: (j['title'] as String?) ?? '',
        content: (j['content'] as String?) ?? '',
        popup: (j['popup'] as bool?) ?? false,
        enabled: (j['enabled'] as bool?) ?? true,
        createdAt: DateTime.tryParse((j['created_at'] as String?) ?? ''),
      );
}
