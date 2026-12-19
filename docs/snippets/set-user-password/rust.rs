client
    .passwords
    .set_user_password(v1::SetUserPasswordRequest {
        user: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e".into()),
        secret: Some(v1::set_user_password_request::Secret::Password(
            "correct horse battery staple".into(),
        )),
        revoke_sessions: Some(true),
        ..Default::default()
    })
    .await?;
