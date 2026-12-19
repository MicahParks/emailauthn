let begun = client
    .passkeys
    .begin_passkey_registration(
        v1::BeginPasskeyRegistrationRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let registration = begun.registration.unwrap_or_default();
let creation_options = begun.creation_options.unwrap_or_default();
