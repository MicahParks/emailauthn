import 'dart:typed_data';

import 'package:connectrpc/connect.dart' as connect;
import 'package:emailauthn/emailauthn.dart';
import 'package:test/test.dart';

void main() {
  final baseUrls = {
    'base URL': 'https://auth.example.com/api',
    'trailing slash': 'https://auth.example.com/api/',
  };
  for (final MapEntry(key: name, value: baseUrl) in baseUrls.entries) {
    test(name, () async {
      final requests = <connect.HttpRequest>[];
      Future<connect.HttpResponse> httpClient(
        connect.HttpRequest request,
      ) async {
        requests.add(request);
        final body = CreateFlowResponse(
          flow: Flow(name: 'projects/p/flows/f'),
          flowToken: 'ea_ft_x',
        ).writeToBuffer();
        return connect.HttpResponse(
          200,
          connect.Headers()..add('content-type', 'application/proto'),
          Stream.value(Uint8List.fromList(body)),
          connect.Headers(),
        );
      }

      final client = EmailAuthn(
        apiKey: 'ea_pk_x',
        baseUrl: baseUrl,
        httpClient: httpClient,
      );
      final response = await client.flows.createFlow(
        CreateFlowRequest(
          intent: FlowIntent.FLOW_INTENT_SIGN_IN,
          email: 'user@example.com',
        ),
      );
      client.close();

      expect(response.flow.name, 'projects/p/flows/f');
      expect(response.flowToken, 'ea_ft_x');
      expect(requests, hasLength(1));
      expect(
        requests.single.url,
        'https://auth.example.com/api/emailauthn.v1.FlowService/CreateFlow',
      );
      expect(requests.single.method, 'POST');
      expect(requests.single.header.get('authorization'), ['Bearer ea_pk_x']);
      expect(requests.single.header.get('content-type'), ['application/proto']);
    });
  }

  final services = <String, Future<Object> Function(EmailAuthn)>{
    'FlowService/CreateFlow': (c) => c.flows.createFlow(CreateFlowRequest()),
    'UserService/GetUser': (c) => c.users.getUser(GetUserRequest()),
    'UserEmailService/ListUserEmails': (c) =>
        c.userEmails.listUserEmails(ListUserEmailsRequest()),
    'SessionService/RefreshSession': (c) =>
        c.sessions.refreshSession(RefreshSessionRequest()),
    'PasswordService/SetUserPassword': (c) =>
        c.passwords.setUserPassword(SetUserPasswordRequest()),
    'TotpService/BeginTotpEnrollment': (c) =>
        c.totp.beginTotpEnrollment(BeginTotpEnrollmentRequest()),
    'PasskeyService/ListPasskeys': (c) =>
        c.passkeys.listPasskeys(ListPasskeysRequest()),
    'SocialIdentityService/ListSocialIdentities': (c) =>
        c.socialIdentities.listSocialIdentities(ListSocialIdentitiesRequest()),
    'GroupService/ListGroups': (c) => c.groups.listGroups(ListGroupsRequest()),
    'ProjectConfigService/GetProjectConfig': (c) =>
        c.projectConfig.getProjectConfig(GetProjectConfigRequest()),
  };
  for (final MapEntry(key: path, value: call) in services.entries) {
    test('calls emailauthn.v1.$path', () async {
      final urls = <String>[];
      Future<connect.HttpResponse> httpClient(
        connect.HttpRequest request,
      ) async {
        urls.add(request.url);
        return connect.HttpResponse(
          200,
          connect.Headers()..add('content-type', 'application/proto'),
          Stream.value(Uint8List(0)),
          connect.Headers(),
        );
      }

      final client = EmailAuthn(
        apiKey: 'ea_sk_x',
        baseUrl: 'https://auth.example.com/api',
        httpClient: httpClient,
      );
      await call(client);
      client.close();

      expect(urls, ['https://auth.example.com/api/emailauthn.v1.$path']);
    });
  }
}
