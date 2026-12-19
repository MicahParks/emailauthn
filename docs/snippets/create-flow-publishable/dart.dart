final client = EmailAuthn(
  apiKey: 'ea_pk_...',
  baseUrl: 'https://auth.example.com/api',
);

final created = await client.flows.createFlow(
  CreateFlowRequest(
    intent: FlowIntent.FLOW_INTENT_SIGN_IN,
    email: 'ada@example.com',
    captchaToken: captchaToken,
  ),
);
final flowName = created.flow.name;
final flowToken = created.flowToken;
