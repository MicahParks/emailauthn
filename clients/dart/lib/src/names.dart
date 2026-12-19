final _uuid = RegExp(
  r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$',
);

String userName(String project, String user) => 'projects/$project/users/$user';

String sessionName(String project, String user, String session) =>
    'projects/$project/users/$user/sessions/$session';

({String project, String user}) parseUserName(String name) {
  final ids = _parse('projects/{project}/users/{user}', name);
  return (project: ids[0], user: ids[1]);
}

({String project, String user, String session}) parseSessionName(String name) {
  final ids = _parse(
    'projects/{project}/users/{user}/sessions/{session}',
    name,
  );
  return (project: ids[0], user: ids[1], session: ids[2]);
}

List<String> _parse(String pattern, String name) {
  final want = pattern.split('/');
  final got = name.split('/');
  if (want.length != got.length) {
    throw FormatException('"$name" is not shaped like $pattern');
  }
  final ids = <String>[];
  for (var i = 0; i < want.length; i++) {
    if (!want[i].startsWith('{')) {
      if (want[i] != got[i]) {
        throw FormatException('"$name" is not shaped like $pattern');
      }
      continue;
    }
    if (!_uuid.hasMatch(got[i])) {
      throw FormatException('"$name" has a malformed ${want[i]}');
    }
    ids.add(got[i]);
  }
  return ids;
}
