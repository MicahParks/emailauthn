use emailauthn::buffa_types::Struct;

let created = client
    .users
    .create_user(v1::CreateUserRequest {
        user: v1::User {
            external_id: Some("usr_1042".into()),
            metadata: Struct::from_fields([("plan", "pro")]).into(),
            custom_claims: Struct::from_fields([("role", "admin")]).into(),
            ..Default::default()
        }
        .into(),
        email: Some("linus@example.com".into()),
        email_verified: Some(true),
        ..Default::default()
    })
    .await?
    .into_owned();
let user = created.user;
