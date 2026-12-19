import { createClient } from "@connectrpc/connect";
import {
  defaultProjectConfig,
  type FlowBackend,
  type FlowUpdate,
  type ProjectConfig as SignInConfig,
} from "@micahparks/emailauthn-web/core";
import { transport } from "~/api/transport";
import type { SignIn } from "~/gen/emailauthn/dashboard/v1/sign_in_pb";
import { SignInService } from "~/gen/emailauthn/dashboard/v1/sign_in_service_pb";
import { AuthFactor, FlowIntent, FlowState, FlowStep } from "~/gen/emailauthn/v1/flow_pb";
import { LinkDecision } from "~/gen/emailauthn/v1/flow_service_pb";
import type { ProjectConfig } from "~/gen/emailauthn/v1/project_config_pb";
import {
  approvalOf,
  callError,
  calling,
  completionFor,
  flowInput,
  signInConfig,
  updateOf,
  viewOf,
} from "~/signin/wire";

const client = createClient(SignInService, transport);

export function dashboardSignInConfig(config: ProjectConfig | undefined): SignInConfig {
  const { branding, links } = defaultProjectConfig;
  return { ...signInConfig(config), branding, links };
}

type Answer = Parameters<typeof updateOf>[2];

export function dashboardBackend(config: SignInConfig): FlowBackend {
  const confirmed = new Set<string>();

  const settle = async (signIn: SignIn | undefined, answer: Answer = {}): Promise<FlowUpdate> => {
    if (!signIn) throw new Error("the answer carried no sign-in");
    const { name, flow } = signIn;
    const view = viewOf(flow, name, confirmed.has(name));
    const codes = (answer.recoveryCodes?.length ?? 0) > 0;
    if (flow?.state !== FlowState.COMPLETED || view.confirmApproval || codes) {
      return updateOf(view, null, answer);
    }
    if (flow.approvedElsewhere) await collect(name);
    return updateOf(view, completionFor(view.email), {});
  };
  const collect = async (name: string): Promise<void> => {
    try {
      const action = { case: "collect", value: { confirmed: true } } as const;
      await client.advanceSignIn({ name, action });
    } catch (error) {
      const known = callError(error);
      if (known.reason !== "FLOW_COMPLETED") throw known;
    }
  };
  const get = async (name: string): Promise<FlowUpdate> =>
    settle((await calling(() => client.getSignIn({ name }))).signIn);
  const advance = (name: string, input: Parameters<FlowBackend["advance"]>[1], captchaToken = "") =>
    calling(() =>
      client.advanceSignIn({
        name,
        action: { case: "input", value: flowInput(input) },
        captchaToken,
      }),
    );

  return {
    config: async () => config,
    create: async (request) => {
      const { signIn } = await calling(() =>
        client.createSignIn({
          intent: FlowIntent.SIGN_IN,
          email: request.email ?? "",
          captchaToken: request.captchaToken ?? "",
          locale: navigator.language,
        }),
      );
      const flow = signIn?.flow;
      const unsent =
        flow?.state === FlowState.ACTIVE &&
        flow.step === FlowStep.FIRST_FACTOR &&
        !flow.emailChallenge &&
        !flow.factors.includes(AuthFactor.PASSWORD);
      if (!signIn || !request.sendEmail || !unsent) return settle(signIn);
      const sent = await advance(
        signIn.name,
        { sendEmail: request.sendEmail },
        request.captchaToken,
      );
      return settle(sent.signIn, sent);
    },
    advance: async (flow, input, captchaToken) => {
      const response = await advance(flow, input, captchaToken);
      return settle(response.signIn, response);
    },
    get,
    confirm: (flow) => {
      confirmed.add(flow);
      return get(flow);
    },
    verifyLink: async (token, decision) => {
      const response = await calling(() =>
        client.verifySignInLink({
          linkToken: token,
          ...(decision && {
            decision: decision === "approve" ? LinkDecision.APPROVE : LinkDecision.DENY,
          }),
        }),
      );
      if (response.decided && decision) return { kind: "decided", decision };
      if (response.approval) return { kind: "approval", approval: approvalOf(response.approval) };
      return { kind: "flow", update: await settle(response.signIn) };
    },
  };
}
