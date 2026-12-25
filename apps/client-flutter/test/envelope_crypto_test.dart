import 'dart:convert';
import 'dart:typed_data';

import 'package:cryptography/cryptography.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:swiftbird_client/models/vpn_models.dart';
import 'package:swiftbird_client/services/envelope_crypto.dart';

void main() {
  test('EnvelopeCrypto verifies Ed25519 signature and decrypts AES-256-GCM payload', () async {
    const info = 'swiftbird-config-envelope-v1';
    final crypto = EnvelopeCrypto();
    final clientKp = await crypto.generateEphemeralKeyPair();
    final clientPub = await clientKp.extractPublicKey();

    // Simulate Control Plane sealing an envelope
    final x25519 = X25519();
    final ed25519 = Ed25519();
    final sha256 = Sha256();
    final aesGcm = AesGcm.with256bits();

    final serverEphKp = await x25519.newKeyPair();
    final serverEphPub = await serverEphKp.extractPublicKey();
    final signingKp = await ed25519.newKeyPair();
    final signingPub = await signingKp.extractPublicKey();

    final shared = await x25519.sharedSecretKey(
      keyPair: serverEphKp,
      remotePublicKey: clientPub,
    );

    final saltHash = await sha256.hash([...serverEphPub.bytes, ...clientPub.bytes]);
    final hkdf = Hkdf(hmac: Hmac.sha256(), outputLength: 32);
    final aesKey = await hkdf.deriveKey(
      secretKey: shared,
      nonce: saltHash.bytes,
      info: utf8.encode(info),
    );

    final now = DateTime.now().toUtc().millisecondsSinceEpoch ~/ 1000;
    final exp = now + 300;
    final aad = ByteData(16)
      ..setUint64(0, now, Endian.big)
      ..setUint64(8, exp, Endian.big);
    final aadBytes = aad.buffer.asUint8List();

    final plaintext = utf8.encode('{"outbounds":[{"type":"vless","tag":"ep-1"}]}');
    final box = await aesGcm.encrypt(plaintext, secretKey: aesKey, aad: aadBytes);
    final cipherWithMac = Uint8List.fromList([...box.cipherText, ...box.mac.bytes]);

    final sigDigest = await sha256.hash([
      ...utf8.encode(info),
      ...serverEphPub.bytes,
      ...box.nonce,
      ...aadBytes,
      ...cipherWithMac,
    ]);
    final sig = await ed25519.sign(sigDigest.bytes, keyPair: signingKp);

    final env = ConfigEnvelope(
      algorithm: 'X25519-HKDF-SHA256-AES256GCM-ED25519',
      serverEphemeralPub: base64Encode(serverEphPub.bytes),
      nonce: base64Encode(box.nonce),
      ciphertext: base64Encode(cipherWithMac),
      issuedAt: now,
      expiresAt: exp,
      signature: base64Encode(sig.bytes),
      signingPubKey: base64Encode(signingPub.bytes),
    );

    final decrypted = await crypto.verifyAndDecryptInMemory(
      envelope: env,
      clientKeyPair: clientKp,
      expectedSigningPubKeyB64: base64Encode(signingPub.bytes),
    );
    expect((decrypted['outbounds'] as List).length, 1);

    // Tampered ciphertext must be rejected
    final tampered = ConfigEnvelope(
      algorithm: env.algorithm,
      serverEphemeralPub: env.serverEphemeralPub,
      nonce: env.nonce,
      ciphertext: base64Encode(utf8.encode('tampered-payload-1234567890')),
      issuedAt: env.issuedAt,
      expiresAt: env.expiresAt,
      signature: env.signature,
      signingPubKey: env.signingPubKey,
    );
    expect(
      () => crypto.verifyAndDecryptInMemory(
        envelope: tampered,
        clientKeyPair: clientKp,
        expectedSigningPubKeyB64: base64Encode(signingPub.bytes),
      ),
      throwsException,
    );
  });
}
