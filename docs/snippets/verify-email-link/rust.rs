let verified = client
    .flows
    .verify_email_link(
        v1::VerifyEmailLinkRequest::default()
            .with_link_token("ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4")
            .with_flow("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9")
            .with_end_user_ip_address("203.0.113.7")
            .with_end_user_agent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
    )
    .await?
    .into_owned();
let access_token = verified.result.access_token.clone().unwrap_or_default();
let refresh_token = verified.result.refresh_token.clone().unwrap_or_default();
