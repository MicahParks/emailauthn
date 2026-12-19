use emailauthn::buffa_types::FieldMask;

let updated = client
    .passkeys
    .update_passkey(v1::UpdatePasskeyRequest {
        passkey: v1::Passkey {
            name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d".into()),
            display_name: Some("Work laptop".into()),
            ..Default::default()
        }
        .into(),
        update_mask: FieldMask::from_paths(["display_name"]).into(),
        ..Default::default()
    })
    .await?
    .into_owned();
let passkey = updated.passkey;
