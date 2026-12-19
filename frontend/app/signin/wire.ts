import { fromJson, toJson, type JsonValue } from "@bufbuild/protobuf";
import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
  EmailauthnError,
  flowView,
  projectConfigFromWire,
  type Completion,
  type FlowInput as WireFlowInput,
  type FlowUpdate,
  type FlowView,
  type LinkApprovalView,
  type ProjectConfig as SignInConfig,
  type WireFlow,
  type WireProjectConfig,
} from "@micahparks/emailauthn-web/core";
import {
  FlowInputSchema,
  FlowIntent,
  FlowSchema,
  type Flow,
  type FlowInput,
} from "~/gen/emailauthn/v1/flow_pb";
import type { LinkApproval } from "~/gen/emailauthn/v1/flow_service_pb";
import { ProjectConfigSchema, type ProjectConfig } from "~/gen/emailauthn/v1/project_config_pb";
import { TotpEnrollmentSchema, type TotpEnrollment } from "~/gen/emailauthn/v1/totp_pb";
import { ErrorInfoSchema } from "~/gen/google/rpc/error_details_pb";

export function callError(error: unknown): EmailauthnError {
  if (error instanceof EmailauthnError) return error;
  if (!(error instanceof ConnectError)) return EmailauthnError.from(error);
  const info = error.findDetails(ErrorInfoSchema)[0];
  const offline = error.cause instanceof TypeError;
  return new EmailauthnError({
    code: offline
      ? "unavailable"
      : Code[error.code].replace(/(?<!^)[A-Z]/g, (letter) => `_${letter}`).toLowerCase(),
    message: error.rawMessage,
    reason: info?.reason ?? "",
    metadata: info?.metadata ?? {},
    cause: error,
  });
}

export async function calling<Response>(call: () => Promise<Response>): Promise<Response> {
  try {
    return await call();
  } catch (error) {
    throw callError(error);
  }
}

export function signInConfig(config: ProjectConfig | undefined): SignInConfig {
  return projectConfigFromWire(
    config ? (toJson(ProjectConfigSchema, config) as WireProjectConfig) : {},
  );
}

export function flowInput(input: WireFlowInput): FlowInput {
  return fromJson(FlowInputSchema, input as JsonValue);
}

export function viewOf(flow: Flow | undefined, name: string, confirmed = false): FlowView {
  const wire = flow ? (toJson(FlowSchema, flow) as WireFlow) : {};
  return flowView({ ...wire, name }, confirmed);
}

export function updateOf(
  flow: FlowView,
  completion: Completion | null,
  answer: { totpEnrollment?: TotpEnrollment; recoveryCodes?: string[]; authorizationUri?: string },
): FlowUpdate {
  const enrollment = answer.totpEnrollment;
  return {
    flow,
    completion,
    extras: {
      ...(enrollment && {
        totpEnrollment: toJson(TotpEnrollmentSchema, enrollment) as NonNullable<
          FlowUpdate["extras"]["totpEnrollment"]
        >,
      }),
      ...(answer.recoveryCodes?.length && { recoveryCodes: answer.recoveryCodes }),
      ...(answer.authorizationUri && { authorizationUri: answer.authorizationUri }),
    },
  };
}

export function completionFor(email: string): Completion {
  return {
    user: { name: "", id: "", email, emailVerified: true, claims: {} },
    userCreated: false,
  };
}

export function approvalOf(approval: LinkApproval): LinkApprovalView {
  return {
    intent: FlowIntent[approval.intent].toLowerCase().replaceAll("_", "-"),
    ipAddress: approval.ipAddress,
    userAgent: approval.userAgent,
    createTime: approval.createTime ? timestampMs(approval.createTime as Timestamp) : null,
    approvable: approval.approvable,
  };
}
