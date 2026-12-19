let revoked = client
    .sessions
    .revoke_session(v1::RevokeSessionRequest {
        target: Some(v1::revoke_session_request::Target::RefreshToken(
            "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v...".into(),
        )),
        ..Default::default()
    })
    .await?
    .into_owned();
let session = revoked.session;
