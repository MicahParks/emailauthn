final response = await client.sessions.listSessions(
  ListSessionsRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
    pageSize: 50,
  ),
);
for (final session in response.sessions) {
  print(session.name);
}
