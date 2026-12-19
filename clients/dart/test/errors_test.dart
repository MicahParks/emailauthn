import 'dart:convert';
import 'dart:typed_data';

import 'package:connectrpc/connect.dart' as connect;
import 'package:emailauthn/emailauthn.dart';
import 'package:test/test.dart';

connect.HttpResponse _refused(List<(String, String)> details) {
  final encoded = [
    for (final (reason, domain) in details)
      jsonEncode({
        'type': 'google.rpc.ErrorInfo',
        'value': base64Encode(
          ErrorInfo(reason: reason, domain: domain).writeToBuffer(),
        ).replaceAll('=', ''),
      }),
  ];
  final body =
      '{"code":"invalid_argument","message":"refused","details":[${encoded.join(',')}]}';
  return connect.HttpResponse(
    400,
    connect.Headers()..add('content-type', 'application/json'),
    Stream.value(Uint8List.fromList(utf8.encode(body))),
    connect.Headers(),
  );
}

void main() {
  final cases = <String, (List<(String, String)>, ErrorReason)>{
    'a known reason': (
      [('CODE_INCORRECT', errorDomain)],
      ErrorReason.ERROR_REASON_CODE_INCORRECT,
    ),
    'a reason after another domain\'s detail': (
      [('OTHER', 'example.com'), ('FLOW_EXPIRED', errorDomain)],
      ErrorReason.ERROR_REASON_FLOW_EXPIRED,
    ),
    'a reason from a newer server': (
      [('FROM_THE_FUTURE', errorDomain)],
      ErrorReason.ERROR_REASON_UNSPECIFIED,
    ),
    'another domain\'s reason': (
      [('CODE_INCORRECT', 'example.com')],
      ErrorReason.ERROR_REASON_UNSPECIFIED,
    ),
    'no details': ([], ErrorReason.ERROR_REASON_UNSPECIFIED),
  };
  for (final MapEntry(key: name, value: (details, want)) in cases.entries) {
    test('reads $name', () async {
      final client = EmailAuthn(
        apiKey: 'ea_sk_x',
        baseUrl: 'https://auth.example.com/api',
        httpClient: (request) async => _refused(details),
      );
      addTearDown(client.close);
      await expectLater(
        client.flows.getFlow(GetFlowRequest()),
        throwsA(isA<ConnectException>().having(reasonOf, 'reason', want)),
      );
    });
  }

  test('has no reason for anything else', () {
    expect(
      reasonOf(StateError('not a Connect error')),
      ErrorReason.ERROR_REASON_UNSPECIFIED,
    );
    expect(reasonOf(null), ErrorReason.ERROR_REASON_UNSPECIFIED);
  });
}
