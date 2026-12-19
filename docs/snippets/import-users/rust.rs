let imported = client
    .users
    .import_users(v1::ImportUsersRequest {
        users: vec![v1::ImportedUser {
            emails: vec![v1::ImportedEmail {
                address: Some("grace@example.com".into()),
                verified: Some(true),
                primary: Some(true),
                ..Default::default()
            }],
            external_id: Some("auth0|64f1c2a9e1b2".into()),
            display_name: Some("Grace Hopper".into()),
            password_hash: v1::PasswordHash {
                algorithm: Some(v1::PasswordHashAlgorithm::Bcrypt.into()),
                encoded: Some("$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy".into()),
                ..Default::default()
            }
            .into(),
            ..Default::default()
        }],
        ..Default::default()
    })
    .await?
    .into_owned();
let results = imported.results;
