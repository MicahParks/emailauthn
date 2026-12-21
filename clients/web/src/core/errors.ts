export const errorDomain = "emailauthn.com";

export type ErrorReason =
  | "API_KEY_INVALID"
  | "SECRET_KEY_REQUIRED"
  | "ORIGIN_NOT_ALLOWED"
  | "REDIRECT_URI_NOT_ALLOWED"
  | "CAPTCHA_REQUIRED"
  | "CAPTCHA_FAILED"
  | "RATE_LIMITED"
  | "EMAIL_NOT_ALLOWED"
  | "EMAIL_INVALID"
  | "CHALLENGE_EXPIRED"
  | "CHALLENGE_ALREADY_VERIFIED"
  | "CHALLENGE_FAILED"
  | "CODE_INCORRECT"
  | "LINK_TOKEN_INVALID"
  | "REFRESH_TOKEN_INVALID"
  | "REFRESH_TOKEN_REUSED"
  | "SESSION_REVOKED"
  | "SESSION_EXPIRED"
  | "USER_BLOCKED"
  | "EMAIL_PROVIDER_NOT_CONFIGURED"
  | "EMAIL_SEND_FAILED"
  | "PASSWORD_INCORRECT"
  | "PASSWORD_TOO_WEAK"
  | "PASSWORD_BREACHED"
  | "TOO_MANY_ATTEMPTS"
  | "TOTP_INCORRECT"
  | "RECOVERY_CODE_INCORRECT"
  | "PASSKEY_INVALID"
  | "REAUTHENTICATION_REQUIRED"
  | "LAST_SIGN_IN_METHOD"
  | (string & {});

export interface ErrorInit {
  code: string;
  message: string;
  reason?: string;
  status?: number;
  retryDelayMs?: number;
  metadata?: Readonly<Record<string, string>>;
  cause?: unknown;
}

export class EmailauthnError extends Error {
  readonly code: string;
  readonly reason: ErrorReason;
  readonly status: number;
  readonly retryDelayMs: number | undefined;
  /** What the reason carries beside itself, such as the `rule` a weak password broke. */
  readonly metadata: Readonly<Record<string, string>>;

  constructor(init: ErrorInit) {
    super(init.message, init.cause === undefined ? undefined : { cause: init.cause });
    this.name = "EmailauthnError";
    this.code = init.code;
    this.reason = init.reason ?? "";
    this.status = init.status ?? 0;
    this.retryDelayMs = init.retryDelayMs;
    this.metadata = init.metadata ?? {};
  }

  static from(error: unknown): EmailauthnError {
    if (error instanceof EmailauthnError) return error;
    const message = error instanceof Error ? error.message : String(error);
    return new EmailauthnError({ code: "unknown", message, cause: error });
  }
}

export function notSignedIn(): EmailauthnError {
  return new EmailauthnError({ code: "unauthenticated", message: "No user is signed in." });
}

const sessionEndReasons = new Set<string>([
  "REFRESH_TOKEN_INVALID",
  "REFRESH_TOKEN_REUSED",
  "SESSION_REVOKED",
  "SESSION_EXPIRED",
  "USER_BLOCKED",
]);

export function endsSession(error: unknown): boolean {
  return error instanceof EmailauthnError && sessionEndReasons.has(error.reason);
}

const flowEndReasons = new Set<string>([
  "FLOW_EXPIRED",
  "FLOW_FAILED",
  "FLOW_COMPLETED",
  "FLOW_TOKEN_INVALID",
  "FLOW_CANCELLED",
  "SESSION_REVOKED",
  "SESSION_EXPIRED",
  "USER_BLOCKED",
]);

/** True for a reason that says the flow is over, or the session it was for: only a new flow can go on. */
export function flowEnded(reason: string): boolean {
  return flowEndReasons.has(reason);
}

const statusCodes: Record<number, string> = {
  400: "internal",
  401: "unauthenticated",
  403: "permission_denied",
  404: "unimplemented",
  429: "unavailable",
  502: "unavailable",
  503: "unavailable",
  504: "unavailable",
};

interface ConnectErrorBody {
  code?: unknown;
  message?: unknown;
  details?: unknown;
}

interface ConnectErrorDetail {
  type?: unknown;
  value?: unknown;
}

export function errorFromResponse(status: number, body: unknown): EmailauthnError {
  const parsed = (typeof body === "object" && body !== null ? body : {}) as ConnectErrorBody;
  const code = typeof parsed.code === "string" ? parsed.code : (statusCodes[status] ?? "unknown");
  const message = typeof parsed.message === "string" ? parsed.message : `HTTP ${status}`;
  let reason = "";
  let metadata: Record<string, string> | undefined;
  let retryDelayMs: number | undefined;
  for (const detail of Array.isArray(parsed.details) ? (parsed.details as ConnectErrorDetail[]) : []) {
    if (typeof detail?.type !== "string" || typeof detail.value !== "string") continue;
    const bytes = decodeBase64(detail.value);
    if (!bytes) continue;
    if (detail.type === "google.rpc.ErrorInfo" && reason === "") {
      const info = readErrorInfo(bytes);
      if (info.domain === errorDomain) ({ reason, metadata } = info);
    } else if (detail.type === "google.rpc.RetryInfo" && retryDelayMs === undefined) {
      retryDelayMs = readRetryDelayMs(bytes);
    }
  }
  return new EmailauthnError({ code, message, reason, status, retryDelayMs, ...(metadata && { metadata }) });
}

export function decodeBase64(text: string): Uint8Array | null {
  try {
    const binary = atob(text.replaceAll("-", "+").replaceAll("_", "/"));
    return Uint8Array.from(binary, (char) => char.charCodeAt(0));
  } catch {
    return null;
  }
}

type Field = { number: number; value: number | Uint8Array };

function readFields(bytes: Uint8Array): Field[] {
  const fields: Field[] = [];
  let at = 0;
  const varint = (): number => {
    let value = 0;
    let scale = 1;
    for (;;) {
      const byte = bytes[at++];
      if (byte === undefined) throw new RangeError("truncated");
      value += (byte & 0x7f) * scale;
      if (byte < 0x80) return value;
      scale *= 128;
    }
  };
  try {
    while (at < bytes.length) {
      const tag = varint();
      const number = Math.floor(tag / 8);
      const wire = tag % 8;
      if (wire === 0) {
        fields.push({ number, value: varint() });
      } else if (wire === 2) {
        const length = varint();
        if (at + length > bytes.length) throw new RangeError("truncated");
        fields.push({ number, value: bytes.subarray(at, at + length) });
        at += length;
      } else if (wire === 1) {
        at += 8;
      } else if (wire === 5) {
        at += 4;
      } else {
        break;
      }
    }
  } catch {
    return fields;
  }
  return fields;
}

function text(fields: Field[], number: number): string {
  const field = fields.find((candidate) => candidate.number === number);
  return field && typeof field.value !== "number" ? new TextDecoder().decode(field.value) : "";
}

function integer(fields: Field[], number: number): number {
  const field = fields.find((candidate) => candidate.number === number);
  return field && typeof field.value === "number" && field.value <= Number.MAX_SAFE_INTEGER ? field.value : 0;
}

function readErrorInfo(bytes: Uint8Array): { reason: string; domain: string; metadata: Record<string, string> } {
  const fields = readFields(bytes);
  const metadata: Record<string, string> = {};
  for (const field of fields) {
    if (field.number !== 3 || typeof field.value === "number") continue;
    const entry = readFields(field.value);
    metadata[text(entry, 1)] = text(entry, 2);
  }
  return { reason: text(fields, 1), domain: text(fields, 2), metadata };
}

function readRetryDelayMs(bytes: Uint8Array): number | undefined {
  const delay = readFields(bytes).find((field) => field.number === 1);
  if (!delay || typeof delay.value === "number") return undefined;
  const duration = readFields(delay.value);
  return integer(duration, 1) * 1000 + integer(duration, 2) / 1e6;
}
