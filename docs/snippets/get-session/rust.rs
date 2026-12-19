let response = client
    .sessions
    .get_session(v1::GetSessionRequest::default().with_name(
        "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
    ))
    .await?
    .into_owned();
let session = response.session;
