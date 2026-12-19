// The JSON shapes of `emailauthn.v1` that a browser sends and reads, written by hand so the package has
// no generated client to carry. Every field is optional, as protobuf JSON omits defaults.

export type Timestamp = string;
/** Seconds with an `s` suffix, such as `600s`. */
export type Duration = string;
type Empty = Record<string, never>;

export type EmailPreset =
  "EMAIL_PRESET_UNSPECIFIED" | "EMAIL_PRESET_CODE_AND_LINK" | "EMAIL_PRESET_CODE_ONLY" | "EMAIL_PRESET_LINK_ONLY";

export type FlowIntent =
  | "FLOW_INTENT_SIGN_IN"
  | "FLOW_INTENT_REAUTHENTICATE"
  | "FLOW_INTENT_VERIFY_EMAIL"
  | "FLOW_INTENT_CHANGE_EMAIL"
  | "FLOW_INTENT_RESET_PASSWORD"
  | "FLOW_INTENT_LINK_IDENTITY";

export type LinkDecision = "LINK_DECISION_UNSPECIFIED" | "LINK_DECISION_APPROVE" | "LINK_DECISION_DENY";

export interface FlowEmailChallenge {
  preset?: EmailPreset;
  codeLength?: number;
  expireTime?: Timestamp;
  remainingAttempts?: number;
  resendTime?: Timestamp;
}

export interface FlowEnrollment {
  required?: boolean;
  factors?: string[];
}

export interface Flow {
  name?: string;
  /** `FLOW_INTENT_…` */
  intent?: string;
  /** `FLOW_STATE_…` */
  state?: string;
  /** `FLOW_STEP_…` */
  step?: string;
  createTime?: Timestamp;
  expireTime?: Timestamp;
  email?: string;
  /** `AUTH_FACTOR_…` */
  factors?: string[];
  emailChallenge?: FlowEmailChallenge;
  passkeyRequestOptions?: string;
  passkeyCreationOptions?: string;
  enrollment?: FlowEnrollment;
  requiredAal?: number;
  amr?: string[];
  remainingAttempts?: number;
  pendingSocialProvider?: string;
  /** `PASSWORD_CHANGE_REASON_…` */
  passwordChangeReason?: string;
  skippable?: boolean;
  captchaRequired?: boolean;
  approvedElsewhere?: boolean;
}

export interface SendEmailInput {
  preset?: EmailPreset;
  redirectUri?: string;
  locale?: string;
}

/** One submission to a flow: exactly one member. */
export interface FlowInput {
  identify?: { email: string };
  sendEmail?: SendEmailInput;
  emailCode?: string;
  password?: string;
  passkeyAssertion?: string;
  startSocial?: { provider: string; returnUri?: string };
  socialResult?: string;
  totpCode?: string;
  recoveryCode?: string;
  newPassword?: string;
  beginTotpEnrollment?: Empty;
  confirmTotpEnrollment?: string;
  beginPasskeyRegistration?: Empty;
  passkeyRegistration?: { credential: string; displayName?: string };
  skip?: Empty;
  restart?: Empty;
  cancel?: Empty;
  forgotPassword?: Empty;
}

export interface UserEmail {
  name?: string;
  address?: string;
  verifyTime?: Timestamp;
  primary?: boolean;
}

/** What a user has to sign in with; only the user and a secret key read it. */
export interface UserCredentials {
  passwordSet?: boolean;
  totpEnrolled?: boolean;
  passkeyCount?: number;
  recoveryCodesRemaining?: number;
  socialProviders?: string[];
  mfaEnrolled?: boolean;
}

export interface User {
  name?: string;
  email?: string;
  emailVerifyTime?: Timestamp;
  displayName?: string;
  emails?: UserEmail[];
  credentials?: UserCredentials;
}

export interface Session {
  name?: string;
  createTime?: Timestamp;
  lastRefreshTime?: Timestamp;
  expireTime?: Timestamp;
  ipAddress?: string;
  userAgent?: string;
  current?: boolean;
}

export interface Passkey {
  name?: string;
  displayName?: string;
  createTime?: Timestamp;
  lastUseTime?: Timestamp;
}

export interface SocialIdentity {
  name?: string;
  /** The provider's id in the project, such as `google`. */
  provider?: string;
  email?: string;
}

export interface SignInResult {
  user?: User;
  userCreated?: boolean;
  session?: Session;
  accessToken?: string;
  accessTokenExpireTime?: Timestamp;
  refreshToken?: string;
}

export interface TotpEnrollment {
  /** The key in base32, for typing into an authenticator app. */
  secret?: string;
  /** The same key as an `otpauth://` URI, for a QR code. */
  otpauthUri?: string;
  expireTime?: Timestamp;
}

export interface CreateFlowRequest {
  intent: FlowIntent;
  email?: string;
  sendEmail?: SendEmailInput;
  minAal?: number;
  locale?: string;
  captchaToken?: string;
  offerEnrollment?: boolean;
}

export interface CreateFlowResponse {
  flow?: Flow;
  flowToken?: string;
}

export interface GetFlowRequest {
  name: string;
  flowToken?: string;
}

export interface GetFlowResponse {
  flow?: Flow;
}

export interface AdvanceFlowRequest {
  name: string;
  flowToken?: string;
  input?: FlowInput;
  /** Hands the result of a DONE flow another browser approved to the browser that started it, once. */
  collect?: { confirmed?: boolean };
  captchaToken?: string;
}

export interface AdvanceFlowResponse {
  flow?: Flow;
  result?: SignInResult;
  totpEnrollment?: TotpEnrollment;
  recoveryCodes?: string[];
  authorizationUri?: string;
}

export interface LinkApproval {
  intent?: string;
  ipAddress?: string;
  userAgent?: string;
  createTime?: Timestamp;
  approvable?: boolean;
}

export interface VerifyEmailLinkRequest {
  linkToken: string;
  flowToken?: string;
  decision?: LinkDecision;
}

export interface VerifyEmailLinkResponse {
  flow?: Flow;
  result?: SignInResult;
  approval?: LinkApproval;
  decided?: boolean;
}

export interface RefreshSessionRequest {
  refreshToken: string;
}

export interface RefreshSessionResponse {
  session?: Session;
  accessToken?: string;
  accessTokenExpireTime?: Timestamp;
  refreshToken?: string;
}

export interface RevokeSessionRequest {
  name?: string;
  refreshToken?: string;
}

export interface RevokeSessionResponse {
  session?: Session;
}

export interface SocialProviderSummary {
  id?: string;
  /** `SOCIAL_PROVIDER_KIND_…` */
  kind?: string;
  displayName?: string;
}

export interface ProjectConfig {
  name?: string;
  productName?: string;
  brandColor?: string;
  brandTextColor?: string;
  logoUri?: string;
  logoDarkUri?: string;
  iconUri?: string;
  firstFactors?: string[];
  emailPreset?: EmailPreset;
  password?: { minLength?: number; maxLength?: number };
  passkeys?: { enabled?: boolean; rpId?: string };
  socialProviders?: SocialProviderSummary[];
  /** `MFA_MODE_…` */
  mfa?: string;
  secondFactors?: string[];
  signUpsEnabled?: boolean;
  /** `provider` is `CAPTCHA_PROVIDER_…`. */
  captcha?: { provider?: string; siteKey?: string };
  links?: { termsUri?: string; privacyUri?: string; supportUri?: string };
  locales?: string[];
  reauthenticationWindow?: Duration;
  oneEmailPerUser?: boolean;
}

export interface GetProjectConfigResponse {
  projectConfig?: ProjectConfig;
}

export interface GetUserResponse {
  user?: User;
}

export interface ChangePasswordRequest {
  user: string;
  /** Left out to set a password after a recent sign-in. */
  currentPassword?: string;
  newPassword: string;
  revokeOtherSessions?: boolean;
}

export interface BeginTotpEnrollmentResponse {
  enrollment?: TotpEnrollment;
}

export interface ConfirmTotpEnrollmentRequest {
  parent: string;
  code: string;
}

/** Recovery codes, shown once: from the first second factor a user adds, or regenerated. */
export interface RecoveryCodesResponse {
  recoveryCodes?: string[];
}

export interface BeginPasskeyRegistrationResponse {
  registration?: string;
  /** WebAuthn creation options as JSON text. */
  creationOptions?: string;
}

export interface FinishPasskeyRegistrationRequest {
  registration: string;
  /** The new credential as JSON text. */
  credential: string;
  displayName?: string;
}

export interface ListPasskeysResponse {
  passkeys?: Passkey[];
}

export interface UpdatePasskeyRequest {
  passkey: Passkey;
  updateMask: string;
}

export interface ListSocialIdentitiesResponse {
  socialIdentities?: SocialIdentity[];
}

export interface ListSessionsRequest {
  parent: string;
  pageSize?: number;
  pageToken?: string;
}

export interface ListSessionsResponse {
  sessions?: Session[];
  nextPageToken?: string;
}

export interface RevokeUserSessionsRequest {
  user: string;
  keepCurrent?: boolean;
}

/** Every message above by its protobuf name, for the test that holds them to the API's own document. */
export interface WireMessages {
  Flow: Flow;
  FlowEmailChallenge: FlowEmailChallenge;
  FlowEnrollment: FlowEnrollment;
  FlowInput: FlowInput;
  SendEmailInput: SendEmailInput;
  SignInResult: SignInResult;
  TotpEnrollment: TotpEnrollment;
  CreateFlowRequest: CreateFlowRequest;
  CreateFlowResponse: CreateFlowResponse;
  GetFlowRequest: GetFlowRequest;
  GetFlowResponse: GetFlowResponse;
  AdvanceFlowRequest: AdvanceFlowRequest;
  AdvanceFlowResponse: AdvanceFlowResponse;
  LinkApproval: LinkApproval;
  VerifyEmailLinkRequest: VerifyEmailLinkRequest;
  VerifyEmailLinkResponse: VerifyEmailLinkResponse;
  User: User;
  Session: Session;
  RefreshSessionRequest: RefreshSessionRequest;
  RefreshSessionResponse: RefreshSessionResponse;
  RevokeSessionRequest: RevokeSessionRequest;
  RevokeSessionResponse: RevokeSessionResponse;
  SocialProviderSummary: SocialProviderSummary;
  ProjectConfig: ProjectConfig;
  GetProjectConfigResponse: GetProjectConfigResponse;
  UserEmail: UserEmail;
  UserCredentials: UserCredentials;
  Passkey: Passkey;
  SocialIdentity: SocialIdentity;
  GetUserResponse: GetUserResponse;
  ChangePasswordRequest: ChangePasswordRequest;
  BeginTotpEnrollmentResponse: BeginTotpEnrollmentResponse;
  ConfirmTotpEnrollmentRequest: ConfirmTotpEnrollmentRequest;
  ConfirmTotpEnrollmentResponse: RecoveryCodesResponse;
  RegenerateRecoveryCodesResponse: RecoveryCodesResponse;
  BeginPasskeyRegistrationResponse: BeginPasskeyRegistrationResponse;
  FinishPasskeyRegistrationRequest: FinishPasskeyRegistrationRequest;
  FinishPasskeyRegistrationResponse: RecoveryCodesResponse;
  ListPasskeysResponse: ListPasskeysResponse;
  UpdatePasskeyRequest: UpdatePasskeyRequest;
  ListSocialIdentitiesResponse: ListSocialIdentitiesResponse;
  ListSessionsRequest: ListSessionsRequest;
  ListSessionsResponse: ListSessionsResponse;
  RevokeUserSessionsRequest: RevokeUserSessionsRequest;
}

export const procedures = {
  createFlow: "emailauthn.v1.FlowService/CreateFlow",
  getFlow: "emailauthn.v1.FlowService/GetFlow",
  advanceFlow: "emailauthn.v1.FlowService/AdvanceFlow",
  verifyEmailLink: "emailauthn.v1.FlowService/VerifyEmailLink",
  refreshSession: "emailauthn.v1.SessionService/RefreshSession",
  revokeSession: "emailauthn.v1.SessionService/RevokeSession",
  getProjectConfig: "emailauthn.v1.ProjectConfigService/GetProjectConfig",
  getUser: "emailauthn.v1.UserService/GetUser",
  deleteUserEmail: "emailauthn.v1.UserEmailService/DeleteUserEmail",
  setPrimaryUserEmail: "emailauthn.v1.UserEmailService/SetPrimaryUserEmail",
  changePassword: "emailauthn.v1.PasswordService/ChangePassword",
  deleteUserPassword: "emailauthn.v1.PasswordService/DeleteUserPassword",
  beginTotpEnrollment: "emailauthn.v1.TotpService/BeginTotpEnrollment",
  confirmTotpEnrollment: "emailauthn.v1.TotpService/ConfirmTotpEnrollment",
  deleteTotpFactor: "emailauthn.v1.TotpService/DeleteTotpFactor",
  regenerateRecoveryCodes: "emailauthn.v1.TotpService/RegenerateRecoveryCodes",
  beginPasskeyRegistration: "emailauthn.v1.PasskeyService/BeginPasskeyRegistration",
  finishPasskeyRegistration: "emailauthn.v1.PasskeyService/FinishPasskeyRegistration",
  listPasskeys: "emailauthn.v1.PasskeyService/ListPasskeys",
  updatePasskey: "emailauthn.v1.PasskeyService/UpdatePasskey",
  deletePasskey: "emailauthn.v1.PasskeyService/DeletePasskey",
  listSocialIdentities: "emailauthn.v1.SocialIdentityService/ListSocialIdentities",
  deleteSocialIdentity: "emailauthn.v1.SocialIdentityService/DeleteSocialIdentity",
  listSessions: "emailauthn.v1.SessionService/ListSessions",
  revokeUserSessions: "emailauthn.v1.SessionService/RevokeUserSessions",
} as const;

export function timestampMs(value: Timestamp | undefined): number | null {
  if (!value) return null;
  const ms = Date.parse(value);
  return Number.isNaN(ms) ? null : ms;
}

/** `FLOW_STEP_FIRST_FACTOR` with the prefix `FLOW_STEP` is `first-factor`; a value with another prefix keeps it. */
export function enumText(value: string | undefined, prefix: string): string {
  const text = value ?? "";
  const bare = text.startsWith(`${prefix}_`) ? text.slice(prefix.length + 1) : text;
  return bare.toLowerCase().replaceAll("_", "-");
}
