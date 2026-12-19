let user_client = Client::new(access_token, std::env::var("EMAILAUTHN_BASE_URL")?)?;
user_client
    .passwords
    .change_password(
        v1::ChangePasswordRequest::default()
            .with_user("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_current_password("correct horse battery staple")
            .with_new_password("tr0ubador and three more words")
            .with_revoke_other_sessions(true),
    )
    .await?;
