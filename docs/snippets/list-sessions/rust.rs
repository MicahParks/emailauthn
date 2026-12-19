let response = client
    .sessions
    .list_sessions(
        v1::ListSessionsRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_page_size(50),
    )
    .await?
    .into_owned();
let sessions = response.sessions;
