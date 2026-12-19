import 'dart:io';
import 'dart:math';

import 'package:emailauthn/emailauthn.dart';

import '../test/readme/access_token_verifier.dart';

Never fail(String message) {
  stderr.writeln(message);
  exit(1);
}

Future<void> expectReason(
  String what,
  Future<Object> call,
  ErrorReason want,
) async {
  try {
    await call;
  } on ConnectException catch (error) {
    final got = reasonOf(error);
    if (got != want) {
      fail('$what: expected ${want.name}, got ${got.name}: $error');
    }
    stdout.writeln('$what refused: ${error.code.name} ${got.name}');
    return;
  }
  fail('$what was accepted');
}

Future<CreateFlowResponse> createReturnedFlow(
  EmailAuthn client,
  String email,
) async {
  final created = await client.flows.createFlow(
    CreateFlowRequest(
      intent: FlowIntent.FLOW_INTENT_SIGN_IN,
      email: email,
      sendEmail: SendEmailInput(
        delivery: EmailDelivery.EMAIL_DELIVERY_RETURNED,
      ),
    ),
  );
  if (created.code.isEmpty) {
    fail('CreateFlow returned no code: step ${created.flow.step.name}');
  }
  return created;
}

Future<void> verifyAccessToken(
  String accessToken,
  SignInResult result,
  String email,
) async {
  final authenticated = await authenticate(
    tokenVerifier,
    'Bearer $accessToken',
  );
  if (authenticated == null) {
    fail('the access token did not verify');
  }
  final (:claims, :user, :session) = authenticated;
  if (user != result.user.name ||
      session != result.session.name ||
      claims.email != email ||
      !claims.emailVerified) {
    fail('the access token names $user and $session for ${claims.email}');
  }
  stdout.writeln(
    'verified the access token for $user, expiring ${claims.expiresAt}',
  );
}

Future<void> main() async {
  final apiKey = Platform.environment['EMAILAUTHN_API_KEY'] ?? '';
  final baseUrl = Platform.environment['EMAILAUTHN_BASE_URL'] ?? '';
  final issuer = Platform.environment['EMAILAUTHN_ISSUER'] ?? '';
  final publishableKey =
      Platform.environment['EMAILAUTHN_PUBLISHABLE_KEY'] ?? '';
  if (apiKey.isEmpty || baseUrl.isEmpty) {
    stdout.writeln(
      'Set EMAILAUTHN_API_KEY to a secret key and EMAILAUTHN_BASE_URL to the instance\'s API base URL to run the round trip.',
    );
    return;
  }
  final client = EmailAuthn(apiKey: apiKey, baseUrl: baseUrl);
  final email =
      'sdk-dart-${Random.secure().nextInt(1 << 32).toRadixString(16)}@example.com';

  final created = await createReturnedFlow(client, email);
  stdout.writeln('created ${created.flow.name} for $email');

  await expectReason(
    'a wrong code',
    client.flows.advanceFlow(
      AdvanceFlowRequest(
        name: created.flow.name,
        flowToken: created.flowToken,
        input: FlowInput(
          emailCode: created.code == '000000' ? '000001' : '000000',
        ),
      ),
    ),
    ErrorReason.ERROR_REASON_CODE_INCORRECT,
  );

  final advanced = await client.flows.advanceFlow(
    AdvanceFlowRequest(
      name: created.flow.name,
      flowToken: created.flowToken,
      input: FlowInput(emailCode: created.code),
    ),
  );
  if (!advanced.hasResult()) {
    fail(
      'the flow did not complete after the code: step ${advanced.flow.step.name}; the test project must allow sign-in by email alone',
    );
  }
  final result = advanced.result;
  if (!result.userCreated || result.user.email != email) {
    fail(
      'the flow returned ${result.user.name} (created: ${result.userCreated})',
    );
  }
  final (:project, :user, :session) = parseSessionName(result.session.name);
  if (userName(project, user) != result.user.name ||
      sessionName(project, user, session) != result.session.name) {
    fail('the session name does not parse back to the user and the session');
  }
  stdout.writeln(
    'signed in ${result.user.name}, session ${result.session.name}',
  );
  if (issuer.isEmpty) {
    stdout.writeln(
      'EMAILAUTHN_ISSUER is not set: the access token is not verified',
    );
  } else {
    await verifyAccessToken(result.accessToken, result, email);
  }

  final refreshed = await client.sessions.refreshSession(
    RefreshSessionRequest(refreshToken: result.refreshToken),
  );
  if (refreshed.refreshToken == result.refreshToken ||
      refreshed.accessToken.isEmpty) {
    fail('refresh did not rotate the refresh token');
  }
  stdout.writeln(
    'refreshed, access token expires ${refreshed.accessTokenExpireTime.toDateTime().toIso8601String()}',
  );
  if (issuer.isNotEmpty) {
    await verifyAccessToken(refreshed.accessToken, result, email);
  }

  final revoked = await client.sessions.revokeSession(
    RevokeSessionRequest(refreshToken: refreshed.refreshToken),
  );
  if (!revoked.session.hasRevokeTime()) {
    fail('revoke did not set revoke_time');
  }
  stdout.writeln('revoked ${revoked.session.name}');
  await expectReason(
    'a refresh after revoking',
    client.sessions.refreshSession(
      RefreshSessionRequest(refreshToken: refreshed.refreshToken),
    ),
    ErrorReason.ERROR_REASON_SESSION_REVOKED,
  );

  final linked = await createReturnedFlow(client, email);
  if (linked.link.isEmpty) {
    stdout.writeln(
      'no link returned: the project has no redirect URI registered',
    );
  } else {
    final token = Uri.parse(linked.link).queryParameters['token'];
    if (token == null) {
      fail('the link has no token query parameter');
    }
    final byLink = await client.flows.verifyEmailLink(
      VerifyEmailLinkRequest(linkToken: token, flow: linked.flow.name),
    );
    if (!byLink.hasResult() ||
        byLink.result.userCreated ||
        byLink.result.user.name != result.user.name) {
      fail('the link did not sign ${result.user.name} in again');
    }
    stdout.writeln('signed in by link, session ${byLink.result.session.name}');
  }

  if (publishableKey.isNotEmpty) {
    final publishable = EmailAuthn(apiKey: publishableKey, baseUrl: baseUrl);
    await expectReason(
      'GetUser with a publishable key',
      publishable.users.getUser(GetUserRequest(name: result.user.name)),
      ErrorReason.ERROR_REASON_SECRET_KEY_REQUIRED,
    );
    publishable.close();
  }

  client.close();
}
