let created = client
    .user_emails
    .create_user_email(
        v1::CreateUserEmailRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_address("ada@work.example"),
    )
    .await?
    .into_owned();
let user_email = created.user_email;
