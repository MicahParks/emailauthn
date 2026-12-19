import { createClient, FlowIntent } from "emailauthn";

const client = createClient({
  apiKey: "ea_pk_...",
  baseUrl: "https://auth.example.com/api",
});

const { flow, flowToken } = await client.flows.createFlow({
  intent: FlowIntent.SIGN_IN,
  email: "ada@example.com",
  captchaToken,
});
console.log(flow?.name, flowToken);
