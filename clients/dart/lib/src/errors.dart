import 'package:connectrpc/connect.dart' show ConnectException;

import 'gen/emailauthn/v1/error_reason.pb.dart';
import 'gen/google/rpc/error_details.pb.dart';

const errorDomain = 'emailauthn.com';

ErrorReason reasonOf(Object? error) {
  if (error is! ConnectException) {
    return ErrorReason.ERROR_REASON_UNSPECIFIED;
  }
  for (final detail in error.details) {
    if (detail.type != 'google.rpc.ErrorInfo') {
      continue;
    }
    final info = ErrorInfo.fromBuffer(detail.value);
    if (info.domain != errorDomain) {
      continue;
    }
    return ErrorReason.values.firstWhere(
      (reason) => reason.name == 'ERROR_REASON_${info.reason}',
      orElse: () => ErrorReason.ERROR_REASON_UNSPECIFIED,
    );
  }
  return ErrorReason.ERROR_REASON_UNSPECIFIED;
}
