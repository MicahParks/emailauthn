use emailauthn::{ErrorReason, reason_of};

let request = v1::AdvanceFlowRequest {
    name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9".into()),
    flow_token: Some("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...".into()),
    action: v1::FlowInput {
        input: Some(v1::flow_input::Input::EmailCode("000000".into())),
        ..Default::default()
    }
    .into(),
    ..Default::default()
};
match client.flows.advance_flow(request).await {
    Ok(advanced) => println!("{:?}", advanced.view().result.user.email),
    Err(err) => match reason_of(&err) {
        ErrorReason::CodeIncorrect => println!("ask again"),
        ErrorReason::ChallengeExpired | ErrorReason::ChallengeFailed => {
            println!("send a new code")
        }
        ErrorReason::FlowExpired | ErrorReason::FlowFailed => println!("start over"),
        _ => return Err(err.into()),
    },
}
