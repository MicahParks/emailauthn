let created = client
    .flows
    .create_flow(
        v1::CreateFlowRequest {
            send_email: v1::SendEmailInput::default()
                .with_delivery(v1::EmailDelivery::Returned)
                .into(),
            ..Default::default()
        }
        .with_intent(v1::FlowIntent::SignIn)
        .with_email("ada@example.com"),
    )
    .await?
    .into_owned();
let code = created.code.unwrap_or_default();
let link = created.link.unwrap_or_default();
