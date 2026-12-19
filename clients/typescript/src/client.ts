import { type Client, type Interceptor, createClient as createServiceClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { FlowService } from "./gen/emailauthn/v1/flow_service_pb.js";
import { GroupService } from "./gen/emailauthn/v1/group_service_pb.js";
import { PasskeyService } from "./gen/emailauthn/v1/passkey_service_pb.js";
import { PasswordService } from "./gen/emailauthn/v1/password_service_pb.js";
import { ProjectConfigService } from "./gen/emailauthn/v1/project_config_service_pb.js";
import { SessionService } from "./gen/emailauthn/v1/session_service_pb.js";
import { SocialIdentityService } from "./gen/emailauthn/v1/social_identity_service_pb.js";
import { TotpService } from "./gen/emailauthn/v1/totp_service_pb.js";
import { UserEmailService } from "./gen/emailauthn/v1/user_email_service_pb.js";
import { UserService } from "./gen/emailauthn/v1/user_service_pb.js";
import { defaultMaxRetries, defaultMaxRetryDelayMs, retryRateLimited } from "./retry.js";

export interface ClientOptions {
  apiKey: string;
  baseUrl: string;
  fetch?: typeof globalThis.fetch;
  maxRetries?: number;
  maxRetryDelayMs?: number;
}

export interface EmailAuthnClient {
  flows: Client<typeof FlowService>;
  users: Client<typeof UserService>;
  userEmails: Client<typeof UserEmailService>;
  sessions: Client<typeof SessionService>;
  passwords: Client<typeof PasswordService>;
  totp: Client<typeof TotpService>;
  passkeys: Client<typeof PasskeyService>;
  socialIdentities: Client<typeof SocialIdentityService>;
  groups: Client<typeof GroupService>;
  projectConfig: Client<typeof ProjectConfigService>;
}

export function createClient(options: ClientOptions): EmailAuthnClient {
  const authorize: Interceptor = (next) => (request) => {
    request.header.set("Authorization", `Bearer ${options.apiKey}`);
    return next(request);
  };
  const maxRetries = options.maxRetries ?? defaultMaxRetries;
  const retry = retryRateLimited(maxRetries, options.maxRetryDelayMs ?? defaultMaxRetryDelayMs);
  const transport = createConnectTransport({
    baseUrl: options.baseUrl,
    interceptors: maxRetries > 0 ? [retry, authorize] : [authorize],
    ...(options.fetch && { fetch: options.fetch }),
  });
  return {
    flows: createServiceClient(FlowService, transport),
    users: createServiceClient(UserService, transport),
    userEmails: createServiceClient(UserEmailService, transport),
    sessions: createServiceClient(SessionService, transport),
    passwords: createServiceClient(PasswordService, transport),
    totp: createServiceClient(TotpService, transport),
    passkeys: createServiceClient(PasskeyService, transport),
    socialIdentities: createServiceClient(SocialIdentityService, transport),
    groups: createServiceClient(GroupService, transport),
    projectConfig: createServiceClient(ProjectConfigService, transport),
  };
}
