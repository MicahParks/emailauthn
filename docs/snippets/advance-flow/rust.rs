let advanced = client
    .flows
    .advance_flow(v1::AdvanceFlowRequest {
        name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9".into()),
        flow_token: Some("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...".into()),
        action: v1::FlowInput {
            input: Some(v1::flow_input::Input::EmailCode("687020".into())),
            ..Default::default()
        }
        .into(),
        end_user_ip_address: Some("203.0.113.7".into()),
        end_user_agent: Some("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)".into()),
        ..Default::default()
    })
    .await?
    .into_owned();
let access_token = advanced.result.access_token.clone().unwrap_or_default();
let refresh_token = advanced.result.refresh_token.clone().unwrap_or_default();
