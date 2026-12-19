import 'dart:convert';

import 'package:crypto/crypto.dart';

import 'gen/emailauthn/v1/event.pb.dart';

const webhookSignatureHeader = 'EmailAuthn-Signature';
const webhookEventHeader = 'EmailAuthn-Event';
const webhookEventIdHeader = 'EmailAuthn-Event-Id';
const webhookDeliveryIdHeader = 'EmailAuthn-Delivery-Id';
const defaultWebhookTolerance = Duration(minutes: 5);

final _timestamp = RegExp(r'^(0|[1-9][0-9]{0,11})$');

class WebhookSignatureException implements Exception {
  const WebhookSignatureException(this.reason);

  final String reason;

  @override
  String toString() => 'WebhookSignatureException: $reason';
}

Event verifyWebhook({
  required String secret,
  required String? signatureHeader,
  required List<int> body,
  Duration tolerance = defaultWebhookTolerance,
}) => verifyWebhookAt(
  DateTime.now(),
  secret: secret,
  signatureHeader: signatureHeader,
  body: body,
  tolerance: tolerance,
);

Event verifyWebhookAt(
  DateTime now, {
  required String secret,
  required String? signatureHeader,
  required List<int> body,
  required Duration tolerance,
}) {
  if (secret.isEmpty) {
    throw ArgumentError.value(secret, 'secret', 'must not be empty');
  }
  var timestamp = '';
  final signatures = <String>[];
  for (final part in (signatureHeader ?? '').split(',')) {
    final field = part.trim();
    if (field.startsWith('t=')) {
      timestamp = field.substring(2);
    } else if (field.startsWith('v1=')) {
      signatures.add(field.substring(3));
    }
  }
  if (!_timestamp.hasMatch(timestamp)) {
    throw const WebhookSignatureException('the header has no timestamp');
  }
  final sent = DateTime.fromMillisecondsSinceEpoch(int.parse(timestamp) * 1000);
  if (now.difference(sent).abs() > tolerance) {
    throw WebhookSignatureException(
      'the timestamp is outside the tolerance of $tolerance',
    );
  }
  // Digest's == compares in constant time.
  final expected = Digest(utf8.encode(signWebhook(secret, timestamp, body)));
  if (!signatures.any((value) => Digest(utf8.encode(value)) == expected)) {
    throw const WebhookSignatureException(
      'the signature does not match the body',
    );
  }
  return Event()..mergeFromProto3Json(
    jsonDecode(utf8.decode(body)),
    ignoreUnknownFields: true,
  );
}

String signWebhook(String secret, String timestamp, List<int> body) => Hmac(
  sha256,
  utf8.encode(secret),
).convert([...utf8.encode('$timestamp.'), ...body]).toString();
