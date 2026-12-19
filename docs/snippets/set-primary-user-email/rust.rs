let updated = client
    .user_emails
    .set_primary_user_email(
        v1::SetPrimaryUserEmailRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"),
    )
    .await?
    .into_owned();
let user_email = updated.user_email;
