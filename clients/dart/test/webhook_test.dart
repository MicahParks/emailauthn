import 'dart:convert';
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';
import 'package:emailauthn/src/webhook.dart' show signWebhook, verifyWebhookAt;
import 'package:test/test.dart';

typedef _Case = ({
  String? header,
  String? secret,
  List<int>? body,
  int offset,
  Duration tolerance,
});

_Case _case(
  String? header, {
  String? secret,
  List<int>? body,
  int offset = 0,
  Duration tolerance = defaultWebhookTolerance,
}) => (
  header: header,
  secret: secret,
  body: body,
  offset: offset,
  tolerance: tolerance,
);

void main() {
  final vectors =
      jsonDecode(File('test/vectors.json').readAsStringSync())
          as Map<String, dynamic>;
  final project = vectors['project'] as String;
  final user = userName(project, vectors['user'] as String);
  final webhook = vectors['webhook'] as Map<String, dynamic>;
  final secret = webhook['secret'] as String;
  final header = webhook['header'] as String;
  final body = utf8.encode(webhook['body'] as String);
  final unix = webhook['timestamp'] as int;
  final signature = header.split('v1=').last;
  final otherHeader = webhook['headerFromOtherSecret'] as String;
  final otherSignature = otherHeader.split('v1=').last;

  Event verify(_Case tc) => verifyWebhookAt(
    DateTime.fromMillisecondsSinceEpoch((unix + tc.offset) * 1000),
    secret: tc.secret ?? secret,
    signatureHeader: tc.header,
    body: tc.body ?? body,
    tolerance: tc.tolerance,
  );

  final accepted = {
    'the backend\'s vector': _case(header),
    'fields in another order': _case('v1=$signature, t=$unix'),
    'unknown fields in the header': _case('$header,v2=later'),
    'a match before another v1': _case('$header,v1=$otherSignature'),
    'a match after another v1': _case('$otherHeader,v1=$signature'),
    'late within the default': _case(header, offset: 300),
    'early within the default': _case(header, offset: -300),
    'late within a wider tolerance': _case(
      header,
      offset: 1800,
      tolerance: const Duration(hours: 1),
    ),
  };
  for (final MapEntry(key: name, value: tc) in accepted.entries) {
    test('accepts $name', () {
      final event = verify(tc);
      expect(event.name, 'events/0195c2de-7c4a-7000-8000-00000000d001');
      expect(event.type, EventType.EVENT_TYPE_SESSION_CREATED);
      expect(event.project, 'projects/$project');
      expect(event.email, 'ada@example.com');
      expect(event.endUser, user);
      expect(event.user.name, user);
      expect(event.user.externalId, 'customer-42');
      expect(event.session.name, '$user/sessions/${vectors['session']}');
    });
  }

  final rejected = {
    'late beyond the default': _case(header, offset: 301),
    'early beyond the default': _case(header, offset: -301),
    'late beyond a tighter tolerance': _case(
      header,
      offset: 120,
      tolerance: const Duration(minutes: 1),
    ),
    'another secret': _case(header, secret: 'whsec_other'),
    'a header signed by another secret': _case(otherHeader),
    'two v1, neither matching': _case(
      '$otherHeader,v1=${signature.substring(0, 32)}',
    ),
    'a changed body': _case(header, body: [...body, 32]),
    'a changed timestamp': _case('t=${unix + 1},v1=$signature'),
    'a padded timestamp': _case('t=0$unix,v1=$signature'),
    'the largest timestamp': _case('t=9223372036854775807,v1=$signature'),
    'an uppercase signature': _case('t=$unix,v1=${signature.toUpperCase()}'),
    'a truncated signature': _case('t=$unix,v1=${signature.substring(0, 32)}'),
    'no signature': _case('t=$unix'),
    'no timestamp': _case('v1=$signature'),
    'an empty header': _case(''),
    'no header': _case(null),
  };
  for (final MapEntry(key: name, value: tc) in rejected.entries) {
    test('rejects $name', () {
      expect(() => verify(tc), throwsA(isA<WebhookSignatureException>()));
    });
  }

  test('refuses an empty secret', () {
    expect(
      () => verify(
        _case('t=$unix,v1=${signWebhook('', '$unix', body)}', secret: ''),
      ),
      throwsArgumentError,
    );
  });

  test('signs like the backend', () {
    expect('t=$unix,v1=${signWebhook(secret, '$unix', body)}', header);
  });

  String headerNow(List<int> body, {Duration age = Duration.zero}) {
    final sent = DateTime.now().subtract(age).millisecondsSinceEpoch ~/ 1000;
    return 't=$sent,v1=${signWebhook(secret, '$sent', body)}';
  }

  test('reads an event from a newer server', () {
    final newer = utf8.encode(
      '{"name":"events/1","type":"EVENT_TYPE_FROM_THE_FUTURE","futureField":{"a":1}}',
    );
    final event = verifyWebhook(
      secret: secret,
      signatureHeader: headerNow(newer),
      body: newer,
    );
    expect(event.name, 'events/1');
    expect(event.type, EventType.EVENT_TYPE_UNSPECIFIED);
  });

  test('tells a signed body that is not an event from a bad signature', () {
    final notAnEvent = utf8.encode('not json');
    expect(
      () => verifyWebhook(
        secret: secret,
        signatureHeader: headerNow(notAnEvent),
        body: notAnEvent,
      ),
      throwsFormatException,
    );
  });

  test('uses the clock', () {
    expect(
      () => verifyWebhook(
        secret: secret,
        signatureHeader: headerNow(body, age: const Duration(hours: 1)),
        body: body,
      ),
      throwsA(isA<WebhookSignatureException>()),
    );
  });
}
