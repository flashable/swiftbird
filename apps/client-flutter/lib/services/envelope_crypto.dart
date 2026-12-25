import 'dart:convert';
import 'dart:typed_data';

import 'package:cryptography/cryptography.dart';

import '../models/vpn_models.dart';

/// Pure-Dart X25519 + HKDF-SHA256 + AES-256-GCM + Ed25519 envelope decryptor.
/// Matches Go services/control-plane/internal/crypto/envelope.go byte-for-byte.
class EnvelopeCrypto {
  static const _hkdfInfo = 'swiftbird-config-envelope-v1';

  final _x25519 = X25519();
  final _ed25519 = Ed25519();
  final _sha256 = Sha256();
  final _aesGcm = AesGcm.with256bits();

  Future<SimpleKeyPair> generateEphemeralKeyPair() async {
    return _x25519.newKeyPair();
  }

  Future<String> exportPublicKeyBase64(SimpleKeyPair kp) async {
    final pub = await kp.extractPublicKey();
    return base64Encode(pub.bytes);
  }

  Future<String> exportPrivateKeyBase64(SimpleKeyPair kp) async {
    final priv = await kp.extractPrivateKeyBytes();
    return base64Encode(priv);
  }

  Future<Map<String, dynamic>> verifyAndDecryptInMemory({
    required ConfigEnvelope envelope,
    required SimpleKeyPair clientKeyPair,
    String? expectedSigningPubKeyB64,
  }) async {
    final nowSec = DateTime.now().toUtc().millisecondsSinceEpoch ~/ 1000;
    if (nowSec > envelope.expiresAt) {
      throw Exception('加密配置令牌已过期');
    }

    final pubKeyB64 = (expectedSigningPubKeyB64 != null &&
            expectedSigningPubKeyB64.isNotEmpty)
        ? expectedSigningPubKeyB64
        : envelope.signingPubKey;

    final signingPubBytes = base64Decode(pubKeyB64);
    final serverEphPubBytes = base64Decode(envelope.serverEphemeralPub);
    final nonceBytes = base64Decode(envelope.nonce);
    final ciphertextWithMac = base64Decode(envelope.ciphertext);
    final signatureBytes = base64Decode(envelope.signature);

    if (ciphertextWithMac.length < 16) {
      throw Exception('加密载荷长度异常');
    }

    final aad = _buildAAD(envelope.issuedAt, envelope.expiresAt);

    // 1. Verify Ed25519 signature over SHA256(hkdfInfo || serverPub || nonce || aad || ciphertext)
    final sigInput = BytesBuilder()
      ..add(utf8.encode(_hkdfInfo))
      ..add(serverEphPubBytes)
      ..add(nonceBytes)
      ..add(aad)
      ..add(ciphertextWithMac);
    final sigDigest = await _sha256.hash(sigInput.toBytes());

    final verified = await _ed25519.verify(
      sigDigest.bytes,
      signature: Signature(
        signatureBytes,
        publicKey: SimplePublicKey(signingPubBytes, type: KeyPairType.ed25519),
      ),
    );
    if (!verified) {
      throw Exception('配置签名校验失败，拒绝注入内核');
    }

    // 2. X25519 ECDH shared secret
    final sharedSecret = await _x25519.sharedSecretKey(
      keyPair: clientKeyPair,
      remotePublicKey:
          SimplePublicKey(serverEphPubBytes, type: KeyPairType.x25519),
    );

    // 3. HKDF-SHA256 with salt = SHA256(serverPub || clientPub)
    final clientPub = await clientKeyPair.extractPublicKey();
    final saltInput = BytesBuilder()
      ..add(serverEphPubBytes)
      ..add(clientPub.bytes);
    final saltDigest = await _sha256.hash(saltInput.toBytes());

    final hkdf = Hkdf(hmac: Hmac.sha256(), outputLength: 32);
    final aesKey = await hkdf.deriveKey(
      secretKey: sharedSecret,
      nonce: saltDigest.bytes,
      info: utf8.encode(_hkdfInfo),
    );

    // 4. AES-256-GCM decrypt (last 16 bytes are authentication tag in Go Seal)
    final macStart = ciphertextWithMac.length - 16;
    final cipherText = ciphertextWithMac.sublist(0, macStart);
    final macBytes = ciphertextWithMac.sublist(macStart);

    final clearBytes = await _aesGcm.decrypt(
      SecretBox(cipherText, nonce: nonceBytes, mac: Mac(macBytes)),
      secretKey: aesKey,
      aad: aad,
    );

    return jsonDecode(utf8.decode(clearBytes)) as Map<String, dynamic>;
  }

  Uint8List _buildAAD(int issuedAt, int expiresAt) {
    final data = ByteData(16);
    data.setUint64(0, issuedAt, Endian.big);
    data.setUint64(8, expiresAt, Endian.big);
    return data.buffer.asUint8List();
  }

  /// Verifies an Ed25519-signed API failover manifest before accepting new endpoints.
  Future<bool> verifySignedManifest({
    required String manifestRaw,
    required String signatureB64,
    required String signingPubKeyB64,
  }) async {
    try {
      return await _ed25519.verify(
        utf8.encode(manifestRaw),
        signature: Signature(
          base64Decode(signatureB64),
          publicKey: SimplePublicKey(
            base64Decode(signingPubKeyB64),
            type: KeyPairType.ed25519,
          ),
        ),
      );
    } catch (_) {
      return false;
    }
  }
}
