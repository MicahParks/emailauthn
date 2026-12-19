import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dart_jsonwebtoken/dart_jsonwebtoken.dart';
import 'package:http/http.dart' as http;

const _accessTokenTypes = {'at+jwt', 'application/at+jwt'};
const _algorithms = {'RS256': 'RSA', 'ES256': 'EC', 'EdDSA': 'OKP'};
const _maxKeySetAge = Duration(minutes: 10);
const _refetchCooldown = Duration(seconds: 30);
const _fetchTimeout = Duration(seconds: 10);
const _minRsaBits = 2048;
final _base64Url = RegExp(r'^[A-Za-z0-9_-]*$');

class InvalidTokenException implements Exception {
  const InvalidTokenException(this.reason, [this.cause]);

  final String reason;
  final Object? cause;

  @override
  String toString() => cause == null
      ? 'InvalidTokenException: $reason'
      : 'InvalidTokenException: $reason: $cause';
}

class AccessTokenClaims {
  AccessTokenClaims({
    required this.issuer,
    required this.subject,
    required List<String> audience,
    required this.expiresAt,
    this.issuedAt,
    this.tokenId = '',
    required this.sessionId,
    this.clientId = '',
    this.authTime,
    this.acr = '',
    List<String> amr = const [],
    this.scope,
    this.email = '',
    this.emailVerified = false,
    List<String> groups = const [],
    this.externalId,
    Map<String, Object?> claims = const {},
  }) : audience = List.unmodifiable(audience),
       amr = List.unmodifiable(amr),
       groups = List.unmodifiable(groups),
       claims = Map.unmodifiable(claims);

  final String issuer;
  final String subject;
  final List<String> audience;
  final DateTime expiresAt;
  final DateTime? issuedAt;
  final String tokenId;
  final String sessionId;
  final String clientId;
  final DateTime? authTime;
  final String acr;
  final List<String> amr;
  final String? scope;
  final String email;
  final bool emailVerified;
  final List<String> groups;
  final String? externalId;
  final Map<String, Object?> claims;
}

class TokenVerifier {
  factory TokenVerifier(String issuer, {http.Client? httpClient}) =>
      tokenVerifierWithClock(issuer, httpClient: httpClient);

  TokenVerifier._(
    this.issuer,
    this.project,
    this._httpClient,
    this._now,
    this._elapsed,
  ) : _keySetUrl = Uri.parse('$issuer/.well-known/jwks.json');

  final String issuer;
  final String project;
  final http.Client? _httpClient;
  final DateTime Function() _now;
  final Duration Function() _elapsed;
  final Uri _keySetUrl;

  Map<String, _Key>? _keys;
  Duration? _fetchedAt;
  Duration? _attemptedAt;
  Object? _fetchError;
  Future<void>? _fetching;

  Future<AccessTokenClaims> verify(String accessToken) async {
    final parts = accessToken.split('.');
    if (parts.length != 3) {
      throw const InvalidTokenException('not a compact JWS');
    }
    final header = _decodeObject(parts[0], 'header');
    final payload = _decodeObject(parts[1], 'payload');
    final signature = _decodeSegment(parts[2], 'signature');

    final typ = header['typ'];
    if (typ is! String || !_accessTokenTypes.contains(typ.toLowerCase())) {
      throw InvalidTokenException('typ ${jsonEncode(typ)} is not at+jwt');
    }
    final alg = header['alg'];
    if (alg is! String || !_algorithms.containsKey(alg)) {
      throw InvalidTokenException('alg ${jsonEncode(alg)} is not allowed');
    }
    final kid = header['kid'];
    if (kid is! String || kid.isEmpty) {
      throw const InvalidTokenException('no kid');
    }
    final key = await _key(kid);
    if (key.kty != _algorithms[alg]) {
      throw InvalidTokenException('key $kid is not a key for $alg');
    }
    if (key.alg != null && key.alg != alg) {
      throw InvalidTokenException('key $kid is for ${key.alg}, not $alg');
    }
    if (key.use != null && key.use != 'sig') {
      throw InvalidTokenException('key $kid is not for signatures');
    }
    if (key.rsaBits != null && key.rsaBits! < _minRsaBits) {
      throw InvalidTokenException('key $kid is shorter than 2048 bits');
    }
    if (!_signatureVerifies(
      alg,
      key.key,
      '${parts[0]}.${parts[1]}',
      signature,
    )) {
      throw const InvalidTokenException('signature does not verify');
    }
    return _claims(payload);
  }

  AccessTokenClaims _claims(Map<String, dynamic> payload) {
    if (payload['iss'] != issuer) {
      throw const InvalidTokenException('iss is not the issuer');
    }
    final aud = payload['aud'];
    final audience = switch (aud) {
      String() => [aud],
      List() when aud.every((value) => value is String) => aud.cast<String>(),
      _ => null,
    };
    if (audience == null || !audience.contains(project)) {
      throw const InvalidTokenException('aud does not name the project');
    }
    final now = _now();
    final expiresAt = _time(payload, 'exp');
    if (expiresAt == null) {
      throw const InvalidTokenException('no exp');
    }
    if (!now.isBefore(expiresAt)) {
      throw const InvalidTokenException('expired');
    }
    final notBefore = _time(payload, 'nbf');
    if (notBefore != null && now.isBefore(notBefore)) {
      throw const InvalidTokenException('not valid yet');
    }
    final subject = _string(payload, 'sub');
    if (subject == null || subject.isEmpty) {
      throw const InvalidTokenException('no sub');
    }
    final sessionId = _string(payload, 'sid');
    if (sessionId == null || sessionId.isEmpty) {
      throw const InvalidTokenException('no sid');
    }
    final emailVerified = payload['email_verified'];
    if (emailVerified != null && emailVerified is! bool) {
      throw const InvalidTokenException('email_verified is not a boolean');
    }
    final claims = payload['claims'];
    if (claims != null && claims is! Map<String, dynamic>) {
      throw const InvalidTokenException('claims is not an object');
    }
    return AccessTokenClaims(
      issuer: issuer,
      subject: subject,
      audience: audience,
      expiresAt: expiresAt,
      issuedAt: _time(payload, 'iat'),
      tokenId: _string(payload, 'jti') ?? '',
      sessionId: sessionId,
      clientId: _string(payload, 'client_id') ?? '',
      authTime: _time(payload, 'auth_time'),
      acr: _string(payload, 'acr') ?? '',
      amr: _strings(payload, 'amr'),
      scope: _string(payload, 'scope'),
      email: _string(payload, 'email') ?? '',
      emailVerified: emailVerified == true,
      groups: _strings(payload, 'groups'),
      externalId: _string(payload, 'external_id'),
      claims: claims as Map<String, dynamic>? ?? const {},
    );
  }

  Future<_Key> _key(String kid) async {
    if (_fetching case final fetching?) {
      await fetching;
    } else if (_keys == null || (_stale() && _cooledDown())) {
      await _refresh();
    }
    if (_keys case final keys? when !keys.containsKey(kid) && _cooledDown()) {
      await _refresh();
    }
    final keys = _keys;
    if (keys == null) {
      throw InvalidTokenException('the key set is unavailable', _fetchError);
    }
    return keys[kid] ?? (throw InvalidTokenException('unknown kid $kid'));
  }

  bool _stale() => _elapsed() - _fetchedAt! >= _maxKeySetAge;

  bool _cooledDown() =>
      _attemptedAt == null || _elapsed() - _attemptedAt! >= _refetchCooldown;

  Future<void> _refresh() =>
      _fetching ??= _fetch().whenComplete(() => _fetching = null);

  Future<void> _fetch() async {
    _attemptedAt = _elapsed();
    try {
      _keys = await _download();
      _fetchedAt = _elapsed();
      _fetchError = null;
    } catch (error) {
      _fetchError = error;
    }
  }

  Future<Map<String, _Key>> _download() async {
    final client = _httpClient ?? http.Client();
    final abort = Completer<void>();
    final timer = Timer(_fetchTimeout, abort.complete);
    try {
      final response = await () async {
        final request = http.AbortableRequest(
          'GET',
          _keySetUrl,
          abortTrigger: abort.future,
        );
        return http.Response.fromStream(await client.send(request));
      }().timeout(_fetchTimeout);
      if (response.statusCode != 200) {
        throw http.ClientException(
          'GET $_keySetUrl: status ${response.statusCode}',
          _keySetUrl,
        );
      }
      final body = jsonDecode(utf8.decode(response.bodyBytes));
      if (body is! Map<String, dynamic> || body['keys'] is! List) {
        throw FormatException('$_keySetUrl is not a JWK set');
      }
      return {
        for (final jwk in body['keys'] as List)
          if (_parseKey(jwk) case (final kid, final key)) kid: key,
      };
    } finally {
      timer.cancel();
      if (_httpClient == null) {
        client.close();
      }
    }
  }
}

TokenVerifier tokenVerifierWithClock(
  String issuer, {
  http.Client? httpClient,
  DateTime Function() now = DateTime.now,
  Duration Function()? elapsed,
}) {
  final trimmed = issuer.replaceFirst(RegExp(r'/+$'), '');
  final uri = Uri.tryParse(trimmed);
  if (uri == null ||
      !(uri.isScheme('http') || uri.isScheme('https')) ||
      uri.host.isEmpty ||
      uri.hasQuery ||
      uri.hasFragment) {
    throw ArgumentError.value(
      issuer,
      'issuer',
      'not an absolute http or https URL',
    );
  }
  final segments = uri.pathSegments;
  if (segments.length < 2 ||
      segments[segments.length - 2] != 'projects' ||
      segments.last.isEmpty) {
    throw ArgumentError.value(
      issuer,
      'issuer',
      'does not end in /projects/{project}',
    );
  }
  return TokenVerifier._(
    trimmed,
    segments.last,
    httpClient,
    now,
    elapsed ?? _stopwatch(),
  );
}

Duration Function() _stopwatch() {
  final stopwatch = Stopwatch()..start();
  return () => stopwatch.elapsed;
}

class _Key {
  _Key(this.kty, this.alg, this.use, this.rsaBits, this.key);

  final String kty;
  final String? alg;
  final String? use;
  final int? rsaBits;
  final JWTKey key;
}

(String, _Key)? _parseKey(Object? jwk) {
  if (jwk is! Map<String, dynamic>) {
    return null;
  }
  final kid = jwk['kid'];
  final kty = jwk['kty'];
  final alg = jwk['alg'];
  final use = jwk['use'];
  if (kid is! String ||
      kty is! String ||
      alg is! String? ||
      use is! String? ||
      (alg != null && !_algorithms.containsKey(alg))) {
    return null;
  }
  try {
    switch (kty) {
      case 'RSA':
        final n = jwk['n'];
        final e = jwk['e'];
        if (n is! String || e is! String) {
          return null;
        }
        final key = JWTKey.fromJWK({'kty': 'RSA', 'n': n, 'e': e});
        return (kid, _Key(kty, alg, use, _bitLength(_decode(n)), key));
      case 'EC':
        final x = jwk['x'];
        final y = jwk['y'];
        if (jwk['crv'] != 'P-256' ||
            x is! String ||
            y is! String ||
            _decode(x).length != 32 ||
            _decode(y).length != 32) {
          return null;
        }
        final key = JWTKey.fromJWK({
          'kty': 'EC',
          'crv': 'P-256',
          'x': x,
          'y': y,
        });
        return (kid, _Key(kty, alg, use, null, key));
      case 'OKP':
        final x = jwk['x'];
        if (jwk['crv'] != 'Ed25519' ||
            x is! String ||
            _decode(x).length != 32) {
          return null;
        }
        final key = JWTKey.fromJWK({'kty': 'OKP', 'crv': 'Ed25519', 'x': x});
        return (kid, _Key(kty, alg, use, null, key));
    }
  } catch (_) {
    return null;
  }
  return null;
}

bool _signatureVerifies(
  String alg,
  JWTKey key,
  String signingInput,
  Uint8List signature,
) {
  if (alg != 'RS256' && signature.length != 64) {
    return false;
  }
  try {
    return JWTAlgorithm.fromName(
      alg,
    ).verify(key, Uint8List.fromList(utf8.encode(signingInput)), signature);
  } catch (_) {
    return false;
  }
}

Uint8List _decode(String value) {
  if (!_base64Url.hasMatch(value)) {
    throw const FormatException('not base64url');
  }
  return base64Url.decode(value.padRight((value.length + 3) ~/ 4 * 4, '='));
}

Uint8List _decodeSegment(String segment, String part) {
  try {
    return _decode(segment);
  } on FormatException catch (error) {
    throw InvalidTokenException('$part is not base64url', error);
  }
}

Map<String, dynamic> _decodeObject(String segment, String part) {
  final bytes = _decodeSegment(segment, part);
  Object? value;
  try {
    value = jsonDecode(utf8.decode(bytes));
  } on FormatException catch (error) {
    throw InvalidTokenException('$part is not JSON', error);
  }
  if (value is! Map<String, dynamic>) {
    throw InvalidTokenException('$part is not a JSON object');
  }
  return value;
}

int _bitLength(Uint8List bytes) {
  var start = 0;
  while (start < bytes.length && bytes[start] == 0) {
    start++;
  }
  if (start == bytes.length) {
    return 0;
  }
  return (bytes.length - start - 1) * 8 + bytes[start].bitLength;
}

DateTime? _time(Map<String, dynamic> payload, String name) {
  final value = payload[name];
  if (value == null) {
    return null;
  }
  if (value is! num || !value.isFinite || value.abs() > 8640000000000) {
    throw InvalidTokenException('$name is not a NumericDate');
  }
  return DateTime.fromMillisecondsSinceEpoch(
    (value * 1000).round(),
    isUtc: true,
  );
}

String? _string(Map<String, dynamic> payload, String name) {
  final value = payload[name];
  if (value != null && value is! String) {
    throw InvalidTokenException('$name is not a string');
  }
  return value as String?;
}

List<String> _strings(Map<String, dynamic> payload, String name) {
  final value = payload[name];
  if (value == null) {
    return const [];
  }
  if (value is! List || !value.every((item) => item is String)) {
    throw InvalidTokenException('$name is not a list of strings');
  }
  return value.cast<String>();
}
