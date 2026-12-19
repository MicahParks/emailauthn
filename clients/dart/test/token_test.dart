import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:dart_jsonwebtoken/dart_jsonwebtoken.dart';
import 'package:emailauthn/emailauthn.dart';
import 'package:emailauthn/src/token.dart' show tokenVerifierWithClock;
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:test/test.dart';

final _vectors =
    jsonDecode(File('test/vectors.json').readAsStringSync())
        as Map<String, dynamic>;
final _issuer = _vectors['issuer'] as String;
final _project = _vectors['project'] as String;
final _client = _vectors['client'] as String;
final _user = _vectors['user'] as String;
final _session = _vectors['session'] as String;
final _tokens = (_vectors['tokens'] as Map<String, dynamic>)
    .cast<String, String>();
final _jwks = _vectors['jwks'] as Map<String, dynamic>;
final _rotatedJwks = _vectors['rotatedJwks'] as Map<String, dynamic>;
final _nowSeconds = _vectors['now'] as int;
final _now = _seconds(_nowSeconds);
final _rsaKid = _header(_tokens['rs256']!)['kid'] as String;

DateTime _seconds(int seconds) =>
    DateTime.fromMillisecondsSinceEpoch(seconds * 1000, isUtc: true);

Map<String, dynamic> _header(String token) =>
    jsonDecode(
          utf8.decode(
            base64Url.decode(base64Url.normalize(token.split('.')[0])),
          ),
        )
        as Map<String, dynamic>;

String _segment(Object json) =>
    base64Url.encode(utf8.encode(jsonEncode(json))).replaceAll('=', '');

String _withHeader(String token, Map<String, dynamic> header) {
  final parts = token.split('.');
  return '${_segment(header)}.${parts[1]}.${parts[2]}';
}

final _testKey = EdDSAPrivateKey(List.filled(32, 7));
const _testKid = 'test-key';
final _testJwk = _testKey.toJWK(keyID: _testKid)..remove('d');

String _signed(Map<String, dynamic> payload) {
  final input =
      '${_segment({'alg': 'EdDSA', 'kid': _testKid, 'typ': 'at+jwt'})}.${_segment(payload)}';
  final signature = JWTAlgorithm.EdDSA.sign(
    _testKey,
    Uint8List.fromList(utf8.encode(input)),
  );
  return '$input.${base64Url.encode(signature).replaceAll('=', '')}';
}

Map<String, dynamic> _payload([Map<String, dynamic> changes = const {}]) => {
  'iss': _issuer,
  'sub': _user,
  'aud': _project,
  'exp': _nowSeconds + 60,
  'sid': _session,
  ...changes,
}..removeWhere((_, value) => value == null);

class _Instance {
  _Instance([Map<String, dynamic>? keySet]) : keySet = keySet ?? _jwks;

  Object? keySet;
  int status = 200;
  int fetches = 0;
  Completer<void>? gate;
  DateTime now = _now;
  Duration elapsed = Duration.zero;

  late final verifier = tokenVerifierWithClock(
    _issuer,
    httpClient: MockClient((request) async {
      fetches++;
      expect(request.method, 'GET');
      expect(request.url.toString(), '$_issuer/.well-known/jwks.json');
      await gate?.future;
      return http.Response(jsonEncode(keySet), status);
    }),
    now: () => now,
    elapsed: () => elapsed,
  );

  void advance(Duration duration) {
    now = now.add(duration);
    elapsed += duration;
  }
}

Matcher _refused(String reason) => throwsA(
  isA<InvalidTokenException>().having(
    (e) => e.reason,
    'reason',
    contains(reason),
  ),
);

Map<String, Object?> _fields(AccessTokenClaims claims) => {
  'issuer': claims.issuer,
  'subject': claims.subject,
  'audience': claims.audience,
  'expiresAt': claims.expiresAt,
  'issuedAt': claims.issuedAt,
  'tokenId': claims.tokenId,
  'sessionId': claims.sessionId,
  'clientId': claims.clientId,
  'authTime': claims.authTime,
  'acr': claims.acr,
  'amr': claims.amr,
  'scope': claims.scope,
  'email': claims.email,
  'emailVerified': claims.emailVerified,
  'groups': claims.groups,
  'externalId': claims.externalId,
  'claims': claims.claims,
};

void main() {
  final base = <String, Object?>{
    'issuer': _issuer,
    'subject': _user,
    'audience': [_project],
    'expiresAt': _seconds(1767226500),
    'issuedAt': _seconds(1767225600),
    'tokenId': '0195c2de-7c4a-7000-8000-00000000d101',
    'sessionId': _session,
    'clientId': _project,
    'authTime': _seconds(1767225600),
    'acr': 'aal1',
    'amr': ['email'],
    'scope': null,
    'email': 'ada@example.com',
    'emailVerified': true,
    'groups': <String>[],
    'externalId': null,
    'claims': <String, Object?>{},
  };

  group('accepts', () {
    final accepted = <String, Map<String, Object?>>{
      'rs256': base,
      'es256': base,
      'eddsa': base,
      'applicationAtJwt': base,
      'customClaims': {
        ...base,
        'acr': 'aal2',
        'amr': ['pwd', 'otp', 'mfa'],
        'emailVerified': false,
        'groups': _vectors['groups'],
        'externalId': 'customer-42',
        'claims': {
          'role': 'admin',
          'plan': {'seats': 5},
        },
      },
      'arrayAudience': {
        ...base,
        'audience': [_project, _client],
        'clientId': _client,
        'scope': 'openid email',
      },
    };
    for (final MapEntry(key: name, value: want) in accepted.entries) {
      test('the $name token', () async {
        final claims = await _Instance().verifier.verify(_tokens[name]!);
        expect(_fields(claims), want);
        expect(claims.expiresAt.isUtc, isTrue);
      });
    }

    test('a token that expires a millisecond from now', () async {
      final instance = _Instance()
        ..now = _seconds(1767226500).subtract(const Duration(milliseconds: 1));
      await instance.verifier.verify(_tokens['rs256']!);
    });

    test('a typ in capitals', () async {
      final instance = _Instance({
        'keys': [..._jwks['keys'] as List, _testJwk],
      });
      final token = _signed(_payload());
      final parts = token.split('.');
      final header = _segment({
        'alg': 'EdDSA',
        'kid': _testKid,
        'typ': 'AT+JWT',
      });
      final signature = JWTAlgorithm.EdDSA.sign(
        _testKey,
        Uint8List.fromList(utf8.encode('$header.${parts[1]}')),
      );
      await instance.verifier.verify(
        '$header.${parts[1]}.${base64Url.encode(signature).replaceAll('=', '')}',
      );
    });
  });

  group('refuses', () {
    final refused = <String, String>{
      'expired': 'expired',
      'noExpiry': 'no exp',
      'wrongIssuer': 'iss',
      'wrongAudience': 'aud',
      'wrongArrayAudience': 'aud',
      'forgedSignature': 'signature does not verify',
      'hs256': 'alg "HS256" is not allowed',
      'unknownKey': 'unknown kid',
      'rotatedKey': 'unknown kid',
      'wrongType': 'typ "JWT" is not at+jwt',
      'noType': 'typ null is not at+jwt',
      'noKeyId': 'no kid',
      'idToken': 'typ "JWT" is not at+jwt',
    };
    for (final MapEntry(key: name, value: reason) in refused.entries) {
      test('the $name token', () {
        expect(_Instance().verifier.verify(_tokens[name]!), _refused(reason));
      });
    }

    test('a token at its exp', () {
      final instance = _Instance()..now = _seconds(1767226500);
      expect(instance.verifier.verify(_tokens['rs256']!), _refused('expired'));
    });

    for (final name in ['rs256', 'es256', 'eddsa']) {
      test('the $name token with another subject', () {
        final [header, payload, signature] = _tokens[name]!.split('.');
        final claims =
            jsonDecode(
                  utf8.decode(base64Url.decode(base64Url.normalize(payload))),
                )
                as Map<String, dynamic>;
        final changed = _segment({...claims, 'sub': _session});
        expect(
          _Instance().verifier.verify('$header.$changed.$signature'),
          _refused('signature does not verify'),
        );
      });
    }

    test('the es256 token with a DER signature', () {
      final [header, payload, signature] = _tokens['es256']!.split('.');
      final raw = base64Url.decode(base64Url.normalize(signature));
      final der = [
        0x30,
        68,
        0x02,
        32,
        ...raw.sublist(0, 32),
        0x02,
        32,
        ...raw.sublist(32),
      ];
      expect(
        _Instance().verifier.verify(
          '$header.$payload.${base64Url.encode(der).replaceAll('=', '')}',
        ),
        _refused('signature does not verify'),
      );
    });

    final malformed = <String, ({String token, String reason})>{
      'empty': (token: '', reason: 'not a compact JWS'),
      'two segments': (token: 'a.b', reason: 'not a compact JWS'),
      'four segments': (token: 'a.b.c.d', reason: 'not a compact JWS'),
      'padding': (
        token: 'eyJhbGciOiJSUzI1NiJ9=.e30.c2ln',
        reason: 'header is not base64url',
      ),
      'not JSON': (token: 'bm90.e30.c2ln', reason: 'header is not JSON'),
      'a header array': (
        token: '${_segment([])}.e30.c2ln',
        reason: 'header is not a JSON object',
      ),
      'a payload string': (
        token: '${_tokens['rs256']!.split('.')[0]}.${_segment('x')}.c2ln',
        reason: 'payload is not a JSON object',
      ),
    };
    for (final MapEntry(key: name, value: tc) in malformed.entries) {
      test('a token that is not a JWT: $name', () {
        expect(_Instance().verifier.verify(tc.token), _refused(tc.reason));
      });
    }

    final headers = <String, ({Map<String, dynamic> header, String reason})>{
      'alg none': (
        header: {'alg': 'none', 'kid': _rsaKid, 'typ': 'at+jwt'},
        reason: 'alg "none" is not allowed',
      ),
      'alg RS512': (
        header: {'alg': 'RS512', 'kid': _rsaKid, 'typ': 'at+jwt'},
        reason: 'alg "RS512" is not allowed',
      ),
      'no kid': (header: {'alg': 'RS256', 'typ': 'at+jwt'}, reason: 'no kid'),
      'an empty kid': (
        header: {'alg': 'RS256', 'kid': '', 'typ': 'at+jwt'},
        reason: 'no kid',
      ),
      'an RSA key named for ES256': (
        header: {'alg': 'ES256', 'kid': _rsaKid, 'typ': 'at+jwt'},
        reason: 'is not a key for ES256',
      ),
      'an RSA key named for EdDSA': (
        header: {'alg': 'EdDSA', 'kid': _rsaKid, 'typ': 'at+jwt'},
        reason: 'is not a key for EdDSA',
      ),
      'typ jwt+at': (
        header: {'alg': 'RS256', 'kid': _rsaKid, 'typ': 'jwt+at'},
        reason: 'is not at+jwt',
      ),
    };
    for (final MapEntry(key: name, value: tc) in headers.entries) {
      test('a header with $name', () {
        expect(
          _Instance().verifier.verify(
            _withHeader(_tokens['rs256']!, tc.header),
          ),
          _refused(tc.reason),
        );
      });
    }

    Map<String, dynamic> withRsaKey(
      Map<String, dynamic> Function(Map<String, dynamic>) change,
    ) => {
      'keys': [
        for (final key in (_jwks['keys'] as List).cast<Map<String, dynamic>>())
          key['kid'] == _rsaKid ? change({...key}) : key,
      ],
    };

    final keys = <String, ({Map<String, dynamic> keySet, String reason})>{
      'use enc': (
        keySet: withRsaKey((key) => key..['use'] = 'enc'),
        reason: 'is not for signatures',
      ),
      'alg ES256': (
        keySet: withRsaKey((key) => key..['alg'] = 'ES256'),
        reason: 'is for ES256, not RS256',
      ),
      'a 1024-bit modulus': (
        keySet: withRsaKey((key) {
          final n = base64Url.decode(base64Url.normalize(key['n'] as String));
          return key
            ..['n'] = base64Url.encode(n.sublist(0, 128)).replaceAll('=', '');
        }),
        reason: 'shorter than 2048 bits',
      ),
      'alg RS512, which is skipped': (
        keySet: withRsaKey((key) => key..['alg'] = 'RS512'),
        reason: 'unknown kid',
      ),
    };
    for (final MapEntry(key: name, value: tc) in keys.entries) {
      test('an RSA key with $name', () {
        expect(
          _Instance(tc.keySet).verifier.verify(_tokens['rs256']!),
          _refused(tc.reason),
        );
      });
    }

    final claims = <String, ({Map<String, dynamic> changes, String reason})>{
      'nbf in the future': (
        changes: {'nbf': _nowSeconds + 1},
        reason: 'not valid yet',
      ),
      'exp as a string': (
        changes: {'exp': '${_nowSeconds + 60}'},
        reason: 'exp is not a NumericDate',
      ),
      'no sub': (changes: {'sub': null}, reason: 'no sub'),
      'an empty sub': (changes: {'sub': ''}, reason: 'no sub'),
      'no sid': (changes: {'sid': null}, reason: 'no sid'),
      'an empty sid': (changes: {'sid': ''}, reason: 'no sid'),
      'no iss': (changes: {'iss': null}, reason: 'iss'),
      'no aud': (changes: {'aud': null}, reason: 'aud'),
      'aud with a number': (
        changes: {
          'aud': [_project, 1],
        },
        reason: 'aud',
      ),
      'email_verified as a string': (
        changes: {'email_verified': 'true'},
        reason: 'email_verified is not a boolean',
      ),
      'amr as a string': (
        changes: {'amr': 'email'},
        reason: 'amr is not a list of strings',
      ),
      'claims as a list': (
        changes: {'claims': []},
        reason: 'claims is not an object',
      ),
    };
    for (final MapEntry(key: name, value: tc) in claims.entries) {
      test('a signed token with $name', () {
        final instance = _Instance({
          'keys': [..._jwks['keys'] as List, _testJwk],
        });
        expect(
          instance.verifier.verify(_signed(_payload(tc.changes))),
          _refused(tc.reason),
        );
      });
    }
  });

  test(
    'a signed token with nbf now, a fractional exp, and unknown claims',
    () async {
      final instance = _Instance({
        'keys': [..._jwks['keys'] as List, _testJwk],
      });
      final claims = await instance.verifier.verify(
        _signed(
          _payload({
            'nbf': _nowSeconds,
            'exp': _nowSeconds + 0.5,
            'added_later': {'x': 1},
          }),
        ),
      );
      expect(claims.expiresAt, _now.add(const Duration(milliseconds: 500)));
      expect(claims.issuedAt, isNull);
      expect(claims.authTime, isNull);
      expect(claims.amr, isEmpty);
      expect(claims.claims, isEmpty);
    },
  );

  group('the key set', () {
    test('is not fetched until the first verification', () async {
      final instance = _Instance();
      expect(instance.verifier.project, _project);
      expect(instance.fetches, 0);
      await instance.verifier.verify(_tokens['rs256']!);
      expect(instance.fetches, 1);
    });

    test('is fetched once for many verifications', () async {
      final instance = _Instance();
      for (final name in ['rs256', 'es256', 'eddsa', 'rs256', 'customClaims']) {
        await instance.verifier.verify(_tokens[name]!);
      }
      expect(instance.fetches, 1);
    });

    test('is fetched once for concurrent verifications', () async {
      final instance = _Instance()..gate = Completer<void>();
      final verifications = [
        for (final name in ['rs256', 'es256', 'eddsa', 'unknownKey'])
          instance.verifier
              .verify(_tokens[name]!)
              .then<Object>((c) => c, onError: (Object e) => e),
      ];
      await Future<void>.delayed(Duration.zero);
      instance.gate!.complete();
      final results = await Future.wait(verifications);
      expect(results.take(3), everyElement(isA<AccessTokenClaims>()));
      expect(results.last, isA<InvalidTokenException>());
      expect(instance.fetches, 1);
    });

    test(
      'is fetched once for concurrent verifications when the fetch fails',
      () async {
        final instance = _Instance()
          ..gate = Completer<void>()
          ..status = 503;
        final verifications = [
          for (final name in ['rs256', 'es256', 'eddsa'])
            expectLater(
              instance.verifier.verify(_tokens[name]!),
              _refused('the key set is unavailable'),
            ),
        ];
        await Future<void>.delayed(Duration.zero);
        instance.gate!.complete();
        await Future.wait(verifications);
        expect(instance.fetches, 1);
        instance.status = 200;
        await instance.verifier.verify(_tokens['rs256']!);
        expect(instance.fetches, 2);
      },
    );

    test('is refetched for an unknown kid, at most every 30 seconds', () async {
      final instance = _Instance();
      await instance.verifier.verify(_tokens['rs256']!);
      instance.keySet = _rotatedJwks;
      instance.advance(const Duration(seconds: 29));
      await expectLater(
        instance.verifier.verify(_tokens['rotatedKey']!),
        _refused('unknown kid'),
      );
      expect(instance.fetches, 1);
      instance.advance(const Duration(seconds: 1));
      await instance.verifier.verify(_tokens['rotatedKey']!);
      expect(instance.fetches, 2);
      await expectLater(
        instance.verifier.verify(_tokens['unknownKey']!),
        _refused('unknown kid'),
      );
      expect(instance.fetches, 2);
      instance.advance(const Duration(seconds: 30));
      await expectLater(
        instance.verifier.verify(_tokens['unknownKey']!),
        _refused('unknown kid'),
      );
      expect(instance.fetches, 3);
    });

    test('ages by elapsed time, not by the wall clock', () async {
      final instance = _Instance();
      await instance.verifier.verify(_tokens['rs256']!);
      instance.now = _now.add(const Duration(minutes: 13));
      await instance.verifier.verify(_tokens['rs256']!);
      expect(instance.fetches, 1);
      instance.now = _now.subtract(const Duration(days: 1));
      instance.elapsed += const Duration(minutes: 10);
      await instance.verifier.verify(_tokens['rs256']!);
      expect(instance.fetches, 2);
    });

    test('is refreshed once it is 10 minutes old', () async {
      final instance = _Instance()
        ..now = _seconds(1767225600).subtract(const Duration(minutes: 30));
      await instance.verifier.verify(_tokens['rs256']!);
      instance.advance(const Duration(minutes: 9, seconds: 59));
      await instance.verifier.verify(_tokens['rs256']!);
      expect(instance.fetches, 1);
      instance.advance(const Duration(seconds: 1));
      await instance.verifier.verify(_tokens['rs256']!);
      expect(instance.fetches, 2);
    });

    test('is kept when a refresh fails', () async {
      final instance = _Instance()
        ..now = _seconds(1767225600).subtract(const Duration(minutes: 30));
      await instance.verifier.verify(_tokens['rs256']!);
      instance.status = 500;
      instance.advance(const Duration(minutes: 11));
      await instance.verifier.verify(_tokens['rs256']!);
      expect(instance.fetches, 2);
      instance.advance(const Duration(seconds: 29));
      await instance.verifier.verify(_tokens['es256']!);
      expect(instance.fetches, 2);
      instance.advance(const Duration(seconds: 1));
      await instance.verifier.verify(_tokens['eddsa']!);
      expect(instance.fetches, 3);
      instance.status = 200;
      instance.keySet = _rotatedJwks;
      instance.advance(const Duration(seconds: 30));
      await instance.verifier.verify(_tokens['rotatedKey']!);
      expect(instance.fetches, 4);
    });

    final unavailable = <String, ({int status, Object? keySet})>{
      'a 500': (status: 500, keySet: _jwks),
      'a 404': (status: 404, keySet: _jwks),
      'a body that is not an object': (status: 200, keySet: ['x']),
      'no keys': (status: 200, keySet: <String, Object?>{}),
    };
    for (final MapEntry(key: name, value: tc) in unavailable.entries) {
      test('refuses every token when its first fetch answers $name', () async {
        final instance = _Instance()
          ..status = tc.status
          ..keySet = tc.keySet;
        await expectLater(
          instance.verifier.verify(_tokens['rs256']!),
          _refused('the key set is unavailable'),
        );
        instance.status = 200;
        instance.keySet = _jwks;
        await instance.verifier.verify(_tokens['rs256']!);
        expect(instance.fetches, 2);
      });
    }

    test('skips keys it does not support', () async {
      final instance = _Instance({
        'keys': [
          'not an object',
          {'kty': 'oct', 'kid': 'secret', 'k': 'c2VjcmV0'},
          {'kty': 'EC', 'kid': 'p384', 'crv': 'P-384', 'x': 'AA', 'y': 'AA'},
          {'kty': 'OKP', 'kid': 'x25519', 'crv': 'X25519', 'x': 'AA'},
          {'kty': 'RSA', 'n': 'AQAB', 'e': 'AQAB'},
          {'kty': 'RSA', 'kid': 'broken', 'n': '!!', 'e': 'AQAB'},
          ..._jwks['keys'] as List,
        ],
      });
      for (final name in ['rs256', 'es256', 'eddsa']) {
        await instance.verifier.verify(_tokens[name]!);
      }
      await expectLater(
        instance.verifier.verify(
          _withHeader(_tokens['rs256']!, {
            'alg': 'RS256',
            'kid': 'broken',
            'typ': 'at+jwt',
          }),
        ),
        _refused('unknown kid'),
      );
    });
  });

  group('the issuer', () {
    test('is trimmed of trailing slashes', () async {
      final verifier = tokenVerifierWithClock(
        '$_issuer//',
        httpClient: MockClient(
          (request) async => http.Response(jsonEncode(_jwks), 200),
        ),
        now: () => _now,
      );
      expect(verifier.issuer, _issuer);
      expect(verifier.project, _project);
      await verifier.verify(_tokens['rs256']!);
    });

    test('names the project', () {
      expect(TokenVerifier(_issuer).project, _project);
      expect(TokenVerifier('http://localhost:8080/projects/p').project, 'p');
    });

    final invalid = {
      'not a URL': 'not a URL',
      'a relative URL': '/api/projects/$_project',
      'another scheme': 'ftp://auth.example.com/api/projects/$_project',
      'no host': 'https:///api/projects/$_project',
      'no project': 'https://auth.example.com/api',
      'an empty project': 'https://auth.example.com/api/projects/',
      'no projects segment': 'https://auth.example.com/api/$_project',
      'a query': 'https://auth.example.com/api/projects/$_project?x=1',
      'a fragment': 'https://auth.example.com/api/projects/$_project#x',
      'empty': '',
    };
    for (final MapEntry(key: name, value: issuer) in invalid.entries) {
      test('is refused with $name', () {
        expect(() => TokenVerifier(issuer), throwsArgumentError);
      });
    }
  });
}
