let revoked = client
    .sessions
    .revoke_user_sessions(
        v1::RevokeUserSessionsRequest::default()
            .with_user("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let revoked_count = revoked.revoked_count.unwrap_or_default();
