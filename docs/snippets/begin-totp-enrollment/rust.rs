let begun = client
    .totp
    .begin_totp_enrollment(
        v1::BeginTotpEnrollmentRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let secret = begun.enrollment.secret.clone().unwrap_or_default();
let otpauth_uri = begun.enrollment.otpauth_uri.clone().unwrap_or_default();
