let response = client
    .users
    .lookup_user(v1::LookupUserRequest {
        key: Some(v1::lookup_user_request::Key::Email(
            "ada@example.com".into(),
        )),
        ..Default::default()
    })
    .await?
    .into_owned();
let user = response.user;
