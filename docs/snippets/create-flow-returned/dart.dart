final created = await client.flows.createFlow(
  CreateFlowRequest(
    intent: FlowIntent.FLOW_INTENT_SIGN_IN,
    email: 'ada@example.com',
    sendEmail: SendEmailInput(
      delivery: EmailDelivery.EMAIL_DELIVERY_RETURNED,
    ),
  ),
);
final code = created.code;
final link = created.link;
