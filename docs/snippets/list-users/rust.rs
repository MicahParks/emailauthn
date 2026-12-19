let response = client
    .users
    .list_users(
        v1::ListUsersRequest::default()
            .with_page_size(50)
            .with_email_contains("@example.com"),
    )
    .await?
    .into_owned();
let users = response.users;
let next_page_token = response.next_page_token.unwrap_or_default();
