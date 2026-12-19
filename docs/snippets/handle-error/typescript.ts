import { ErrorReason, reasonOf } from "emailauthn";

try {
  await client.flows.advanceFlow({
    name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    flowToken: "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
    action: {
      case: "input",
      value: { input: { case: "emailCode", value: "000000" } },
    },
  });
} catch (error) {
  switch (reasonOf(error)) {
    case ErrorReason.CODE_INCORRECT:
      console.log("That code is not right.");
      break;
    case ErrorReason.CHALLENGE_EXPIRED:
    case ErrorReason.CHALLENGE_FAILED:
      console.log("Ask for a new code.");
      break;
    case ErrorReason.FLOW_EXPIRED:
    case ErrorReason.FLOW_FAILED:
      console.log("Start again.");
      break;
    default:
      throw error;
  }
}
