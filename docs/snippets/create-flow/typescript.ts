import { FlowIntent } from "emailauthn";

const { flow, flowToken } = await client.flows.createFlow({
  intent: FlowIntent.SIGN_IN,
  email: "ada@example.com",
  endUserIpAddress: "203.0.113.7",
  endUserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
});
console.log(flow?.name, flowToken);
