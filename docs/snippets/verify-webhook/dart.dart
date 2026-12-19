import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

Future<void> webhook(HttpRequest request) async {
  final body = [for (final chunk in await request.toList()) ...chunk];
  try {
    final event = verifyWebhook(
      secret: Platform.environment['EMAILAUTHN_WEBHOOK_SECRET']!,
      signatureHeader: request.headers.value(webhookSignatureHeader),
      body: body,
    );
    if (event.type == EventType.EVENT_TYPE_USER_CREATED) {
      print('${event.endUser} ${event.email}');
    }
    request.response.statusCode = HttpStatus.noContent;
  } on WebhookSignatureException {
    request.response.statusCode = HttpStatus.badRequest;
  }
  await request.response.close();
}
