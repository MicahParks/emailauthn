import 'dart:convert';
import 'dart:typed_data';

import 'package:connectrpc/connect.dart' as connect;
import 'package:emailauthn/emailauthn.dart';
import 'package:fixnum/fixnum.dart';
import 'package:protobuf/well_known_types/google/protobuf/duration.pb.dart'
    as pb;
import 'package:test/test.dart';

String _detail(String type, List<int> value) => jsonEncode({
  'type': type,
  'value': base64Encode(value).replaceAll('=', ''),
});

connect.HttpResponse _limited(String reason, Duration? delay) {
  final details = [
    _detail(
      'google.rpc.ErrorInfo',
      ErrorInfo(reason: reason, domain: 'emailauthn.com').writeToBuffer(),
    ),
    if (delay != null)
      _detail(
        'google.rpc.RetryInfo',
        RetryInfo(
          retryDelay: pb.Duration(
            seconds: Int64(delay.inSeconds),
            nanos: delay.inMicroseconds.remainder(1000000) * 1000,
          ),
        ).writeToBuffer(),
      ),
  ];
  final body =
      '{"code":"resource_exhausted","message":"slow down","details":[${details.join(',')}]}';
  return connect.HttpResponse(
    429,
    connect.Headers()..add('content-type', 'application/json'),
    Stream.value(Uint8List.fromList(utf8.encode(body))),
    connect.Headers(),
  );
}

connect.HttpResponse _ok() => connect.HttpResponse(
  200,
  connect.Headers()..add('content-type', 'application/proto'),
  Stream.value(
    Uint8List.fromList(
      CreateFlowResponse(
        flow: Flow(name: 'projects/p/flows/f'),
      ).writeToBuffer(),
    ),
  ),
  connect.Headers(),
);

typedef _Case = ({
  int failures,
  String reason,
  Duration? delay,
  int maxRetries,
  Duration maxRetryDelay,
  int calls,
  bool succeeds,
});

_Case _case({
  required int failures,
  String reason = 'RATE_LIMITED',
  Duration? delay = const Duration(milliseconds: 10),
  int maxRetries = defaultMaxRetries,
  Duration maxRetryDelay = defaultMaxRetryDelay,
  required int calls,
  required bool succeeds,
}) => (
  failures: failures,
  reason: reason,
  delay: delay,
  maxRetries: maxRetries,
  maxRetryDelay: maxRetryDelay,
  calls: calls,
  succeeds: succeeds,
);

void main() {
  final cases = <String, _Case>{
    'retried after the delay': _case(failures: 2, calls: 3, succeeds: true),
    'gives up after two retries': _case(failures: 3, calls: 3, succeeds: false),
    'a delay above the cap': _case(
      failures: 1,
      delay: const Duration(hours: 1),
      calls: 1,
      succeeds: false,
    ),
    'no RetryInfo': _case(failures: 1, delay: null, calls: 1, succeeds: false),
    'another reason': _case(
      failures: 1,
      reason: 'PLAN_LIMIT_REACHED',
      calls: 1,
      succeeds: false,
    ),
    'turned off': _case(failures: 1, maxRetries: 0, calls: 1, succeeds: false),
    'one retry': _case(failures: 2, maxRetries: 1, calls: 2, succeeds: false),
    'a lowered cap': _case(
      failures: 1,
      maxRetryDelay: const Duration(milliseconds: 5),
      calls: 1,
      succeeds: false,
    ),
    'a delay equal to the cap': _case(
      failures: 1,
      maxRetryDelay: const Duration(milliseconds: 10),
      calls: 2,
      succeeds: true,
    ),
  };
  for (final MapEntry(key: name, value: tc) in cases.entries) {
    test(name, () async {
      var calls = 0;
      Future<connect.HttpResponse> httpClient(
        connect.HttpRequest request,
      ) async {
        calls++;
        return calls <= tc.failures ? _limited(tc.reason, tc.delay) : _ok();
      }

      final client = EmailAuthn(
        apiKey: 'ea_sk_x',
        baseUrl: 'https://auth.example.com/api',
        httpClient: httpClient,
        maxRetries: tc.maxRetries,
        maxRetryDelay: tc.maxRetryDelay,
      );
      final call = client.flows.createFlow(
        CreateFlowRequest(email: 'user@example.com'),
      );
      if (tc.succeeds) {
        expect((await call).flow.name, 'projects/p/flows/f');
      } else {
        await expectLater(
          call,
          throwsA(
            isA<ConnectException>().having(
              (e) => e.code,
              'code',
              Code.resourceExhausted,
            ),
          ),
        );
      }
      expect(calls, tc.calls);
      client.close();
    });
  }

  test('stops waiting when the call is aborted', () async {
    var calls = 0;
    Future<connect.HttpResponse> httpClient(connect.HttpRequest request) async {
      calls++;
      return calls == 1
          ? _limited('RATE_LIMITED', const Duration(milliseconds: 1500))
          : _ok();
    }

    final client = EmailAuthn(
      apiKey: 'ea_sk_x',
      baseUrl: 'https://auth.example.com/api',
      httpClient: httpClient,
    );
    final signal = CancelableSignal();
    final started = DateTime.now();
    final call = client.flows.createFlow(
      CreateFlowRequest(email: 'user@example.com'),
      signal: signal,
    );
    await Future<void>.delayed(const Duration(milliseconds: 50));
    signal.cancel();
    await expectLater(call, throwsA(isA<ConnectException>()));
    expect(calls, 1);
    expect(
      DateTime.now().difference(started),
      lessThan(const Duration(seconds: 1)),
    );
    client.close();
  });
}
