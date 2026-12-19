let regenerated = client
    .totp
    .regenerate_recovery_codes(
        v1::RegenerateRecoveryCodesRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let recovery_codes = regenerated.recovery_codes;
