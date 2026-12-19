import 'dart:convert';
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';
import 'package:test/test.dart';

import 'readme/access_token_verifier.dart';

void main() {
  final vectors =
      jsonDecode(File('test/vectors.json').readAsStringSync())
          as Map<String, dynamic>;
  final project = vectors['project'] as String;
  final user = vectors['user'] as String;
  final session = vectors['session'] as String;

  group('the access token code', () {
    final local = vectors['local'] as Map<String, dynamic>;
    final issuer = local['issuer'] as String;
    final tokens = (local['tokens'] as Map<String, dynamic>)
        .cast<String, String>();
    final verifier = TokenVerifier(issuer);
    late HttpServer server;

    setUpAll(() async {
      final address = Uri.parse(issuer);
      server = await HttpServer.bind(address.host, address.port);
      server.listen((request) {
        if (request.uri.path == '${address.path}/.well-known/jwks.json') {
          request.response.headers.contentType = ContentType.json;
          request.response.write(jsonEncode(vectors['jwks']));
        } else {
          request.response.statusCode = HttpStatus.notFound;
        }
        request.response.close();
      });
    });

    tearDownAll(() => server.close(force: true));

    for (final name in [
      'rs256',
      'es256',
      'eddsa',
      'customClaims',
      'arrayAudience',
      'applicationAtJwt',
    ]) {
      test('accepts the backend\'s $name token', () async {
        final authenticated = await authenticate(
          verifier,
          'Bearer ${tokens[name]}',
        );
        expect(authenticated, isNotNull);
        expect(authenticated!.user, 'projects/$project/users/$user');
        expect(
          authenticated.session,
          'projects/$project/users/$user/sessions/$session',
        );
        expect(authenticated.claims.issuer, issuer);
        expect(authenticated.claims.email, 'ada@example.com');
      });
    }

    for (final name in [
      'expired',
      'noExpiry',
      'wrongIssuer',
      'wrongAudience',
      'wrongArrayAudience',
      'forgedSignature',
      'hs256',
      'rotatedKey',
      'unknownKey',
      'wrongType',
      'noType',
      'idToken',
    ]) {
      test('refuses the $name token', () async {
        expect(await authenticate(verifier, 'Bearer ${tokens[name]}'), isNull);
      });
    }

    test('refuses a header that is not a bearer token', () async {
      expect(await authenticate(verifier, tokens['rs256']!), isNull);
    });
  });
}
