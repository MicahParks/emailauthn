import 'dart:convert';
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';
import 'package:test/test.dart';

void main() {
  final names =
      (jsonDecode(File('test/vectors.json').readAsStringSync())
              as Map<String, dynamic>)['names']
          as Map<String, dynamic>;
  final project = names['project'] as String;
  final user = names['user'] as String;
  final session = names['session'] as String;

  test('builds a user name', () {
    expect(userName(project, user), names['userName']);
  });

  test('builds a session name', () {
    expect(sessionName(project, user, session), names['sessionName']);
  });

  test('parses a user name', () {
    expect(parseUserName(names['userName'] as String), (
      project: project,
      user: user,
    ));
  });

  test('parses a session name', () {
    expect(parseSessionName(names['sessionName'] as String), (
      project: project,
      user: user,
      session: session,
    ));
  });

  for (final name in (names['invalidUserNames'] as List).cast<String>()) {
    test('refuses the user name ${jsonEncode(name)}', () {
      expect(() => parseUserName(name), throwsFormatException);
    });
  }

  for (final name in (names['invalidSessionNames'] as List).cast<String>()) {
    test('refuses the session name ${jsonEncode(name)}', () {
      expect(() => parseSessionName(name), throwsFormatException);
    });
  }
}
