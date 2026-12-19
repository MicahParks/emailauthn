import 'package:connectrpc/connect.dart' as connect;
import 'package:connectrpc/protobuf.dart';
import 'package:connectrpc/protocol/connect.dart' as protocol;

import 'gen/emailauthn/v1/flow_service.connect.client.dart';
import 'gen/emailauthn/v1/group_service.connect.client.dart';
import 'gen/emailauthn/v1/passkey_service.connect.client.dart';
import 'gen/emailauthn/v1/password_service.connect.client.dart';
import 'gen/emailauthn/v1/project_config_service.connect.client.dart';
import 'gen/emailauthn/v1/session_service.connect.client.dart';
import 'gen/emailauthn/v1/social_identity_service.connect.client.dart';
import 'gen/emailauthn/v1/totp_service.connect.client.dart';
import 'gen/emailauthn/v1/user_email_service.connect.client.dart';
import 'gen/emailauthn/v1/user_service.connect.client.dart';
import 'http_client_io.dart'
    if (dart.library.js_interop) 'http_client_web.dart';
import 'retry.dart';

class EmailAuthn {
  factory EmailAuthn({
    required String apiKey,
    required String baseUrl,
    connect.HttpClient? httpClient,
    List<connect.Interceptor> interceptors = const [],
    int maxRetries = defaultMaxRetries,
    Duration maxRetryDelay = defaultMaxRetryDelay,
  }) {
    void Function() close = () {};
    if (httpClient == null) {
      final owned = createHttpClient();
      httpClient = owned.client;
      close = owned.close;
    }
    return EmailAuthn._(
      protocol.Transport(
        baseUrl: baseUrl,
        codec: const ProtoCodec(),
        httpClient: httpClient,
        interceptors: [
          if (maxRetries > 0) retryRateLimited(maxRetries, maxRetryDelay),
          _authorize(apiKey),
          ...interceptors,
        ],
      ),
      close,
    );
  }

  EmailAuthn._(connect.Transport transport, this._close)
    : flows = FlowServiceClient(transport),
      users = UserServiceClient(transport),
      userEmails = UserEmailServiceClient(transport),
      sessions = SessionServiceClient(transport),
      passwords = PasswordServiceClient(transport),
      totp = TotpServiceClient(transport),
      passkeys = PasskeyServiceClient(transport),
      socialIdentities = SocialIdentityServiceClient(transport),
      groups = GroupServiceClient(transport),
      projectConfig = ProjectConfigServiceClient(transport);

  final FlowServiceClient flows;
  final UserServiceClient users;
  final UserEmailServiceClient userEmails;
  final SessionServiceClient sessions;
  final PasswordServiceClient passwords;
  final TotpServiceClient totp;
  final PasskeyServiceClient passkeys;
  final SocialIdentityServiceClient socialIdentities;
  final GroupServiceClient groups;
  final ProjectConfigServiceClient projectConfig;
  final void Function() _close;

  void close() => _close();
}

connect.Interceptor _authorize(String apiKey) {
  return <I extends Object, O extends Object>(next) {
    return (request) {
      request.headers['authorization'] = 'Bearer $apiKey';
      return next(request);
    };
  };
}
