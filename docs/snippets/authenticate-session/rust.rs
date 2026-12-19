let authenticated = client
    .sessions
    .authenticate_session(v1::AuthenticateSessionRequest::default().with_access_token(
        "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
    ))
    .await?
    .into_owned();
let user = authenticated.user;
let session = authenticated.session;
