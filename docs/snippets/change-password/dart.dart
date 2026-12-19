final userClient = EmailAuthn(
  apiKey: accessToken,
  baseUrl: Platform.environment['EMAILAUTHN_BASE_URL']!,
);
await userClient.passwords.changePassword(
  ChangePasswordRequest(
    user: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
    currentPassword: 'correct horse battery staple',
    newPassword: 'tr0ubador and three more words',
    revokeOtherSessions: true,
  ),
);
