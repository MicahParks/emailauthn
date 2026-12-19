import { EmailDelivery, FlowIntent } from "emailauthn";

const { flow, flowToken, code, link } = await client.flows.createFlow({
  intent: FlowIntent.SIGN_IN,
  email: "ada@example.com",
  sendEmail: { delivery: EmailDelivery.RETURNED },
});
