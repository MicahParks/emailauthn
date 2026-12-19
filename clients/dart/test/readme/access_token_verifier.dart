import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

final tokenVerifier = TokenVerifier(Platform.environment['EMAILAUTHN_ISSUER']!);

Future<({AccessTokenClaims claims, String user, String session})?> authenticate(
  TokenVerifier verifier,
  String authorization,
) async {
  if (!authorization.startsWith('Bearer ')) {
    return null;
  }
  final AccessTokenClaims claims;
  try {
    claims = await verifier.verify(authorization.substring(7));
  } on InvalidTokenException {
    return null;
  }
  return (
    claims: claims,
    user: userName(verifier.project, claims.subject),
    session: sessionName(verifier.project, claims.subject, claims.sessionId),
  );
}
