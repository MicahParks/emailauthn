import 'dart:async';
import 'dart:math';

import 'package:connectrpc/connect.dart' as connect;

import 'errors.dart';
import 'gen/emailauthn/v1/error_reason.pb.dart';
import 'gen/google/rpc/error_details.pb.dart';

const defaultMaxRetries = 2;
const defaultMaxRetryDelay = Duration(seconds: 2);

const _maxJitterMicroseconds = 100000;
final _random = Random();

connect.Interceptor retryRateLimited(int maxRetries, Duration maxRetryDelay) {
  return <I extends Object, O extends Object>(next) {
    return (request) async {
      for (var retries = 0; ; retries++) {
        try {
          return await next(request);
        } on connect.ConnectException catch (error) {
          final delay = request is connect.UnaryRequest<I, O>
              ? rateLimitDelay(error, maxRetryDelay)
              : null;
          if (delay == null || retries >= maxRetries) {
            rethrow;
          }
          final wait =
              delay +
              Duration(microseconds: _random.nextInt(_maxJitterMicroseconds));
          if (!await _sleep(wait, request.signal)) {
            rethrow;
          }
        }
      }
    };
  };
}

Duration? rateLimitDelay(
  connect.ConnectException error,
  Duration maxRetryDelay,
) {
  if (error.code != connect.Code.resourceExhausted ||
      reasonOf(error) != ErrorReason.ERROR_REASON_RATE_LIMITED) {
    return null;
  }
  for (final detail in error.details) {
    if (detail.type != 'google.rpc.RetryInfo') {
      continue;
    }
    final retry = RetryInfo.fromBuffer(detail.value);
    if (!retry.hasRetryDelay()) {
      continue;
    }
    final microseconds =
        retry.retryDelay.seconds.toInt() * Duration.microsecondsPerSecond +
        retry.retryDelay.nanos ~/ 1000;
    final delay = Duration(microseconds: max(microseconds, 0));
    return delay <= maxRetryDelay ? delay : null;
  }
  return null;
}

Future<bool> _sleep(Duration wait, connect.AbortSignal signal) {
  return Future.any([
    Future.delayed(wait, () => true),
    signal.future.then((_) => false),
  ]);
}
