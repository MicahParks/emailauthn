import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

final client = EmailAuthn(
  apiKey: Platform.environment['EMAILAUTHN_API_KEY']!,
  baseUrl: Platform.environment['EMAILAUTHN_BASE_URL']!,
);
