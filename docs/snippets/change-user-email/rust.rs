let changed = client
    .user_emails
    .change_user_email(
        v1::ChangeUserEmailRequest::default()
            .with_user("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_address("ada@work.example"),
    )
    .await?
    .into_owned();
let user_email = changed.user_email;
