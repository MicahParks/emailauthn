let refreshed = client
    .sessions
    .refresh_session(
        v1::RefreshSessionRequest::default()
            .with_refresh_token("ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...")
            .with_end_user_ip_address("203.0.113.7")
            .with_end_user_agent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
    )
    .await?
    .into_owned();
let access_token = refreshed.access_token.unwrap_or_default();
let refresh_token = refreshed.refresh_token.unwrap_or_default();
