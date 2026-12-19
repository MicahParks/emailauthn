import { fromJsonString } from "@bufbuild/protobuf";
import { type Event, EventSchema } from "./gen/emailauthn/v1/event_pb.js";

export const webhookSignatureHeader = "EmailAuthn-Signature";
export const webhookEventHeader = "EmailAuthn-Event";
export const webhookEventIdHeader = "EmailAuthn-Event-Id";
export const webhookDeliveryIdHeader = "EmailAuthn-Delivery-Id";
export const defaultWebhookToleranceSeconds = 300;

export class WebhookSignatureError extends Error {
  override name = "WebhookSignatureError";
}

export interface VerifyWebhookOptions {
  secret: string;
  signature: string | null | undefined;
  body: string | Uint8Array | ArrayBuffer;
  toleranceSeconds?: number;
}

export async function verifyWebhook(options: VerifyWebhookOptions): Promise<Event> {
  if (!options.secret) {
    throw new TypeError("the webhook secret is empty");
  }
  const tolerance = options.toleranceSeconds ?? defaultWebhookToleranceSeconds;
  let timestamp = "";
  const signatures: string[] = [];
  for (const part of (options.signature ?? "").split(",")) {
    const [key, ...rest] = part.trim().split("=");
    if (key === "t") {
      timestamp = rest.join("=");
    } else if (key === "v1") {
      signatures.push(rest.join("="));
    }
  }
  if (!/^(0|[1-9][0-9]*)$/.test(timestamp)) {
    throw new WebhookSignatureError("the header has no timestamp");
  }
  if (!(Math.abs(Date.now() - Number(timestamp) * 1000) <= tolerance * 1000)) {
    throw new WebhookSignatureError(`the timestamp is outside the tolerance of ${tolerance} seconds`);
  }
  const encoder = new TextEncoder();
  const body = typeof options.body === "string" ? encoder.encode(options.body) : new Uint8Array(options.body);
  const expected = await sign(options.secret, timestamp, body);
  if (!signatures.some((signature) => equalInConstantTime(signature, expected))) {
    throw new WebhookSignatureError("the signature does not match the body");
  }
  return fromJsonString(EventSchema, new TextDecoder().decode(body), { ignoreUnknownFields: true });
}

async function sign(secret: string, timestamp: string, body: Uint8Array): Promise<string> {
  const encoder = new TextEncoder();
  const prefix = encoder.encode(`${timestamp}.`);
  const signed = new Uint8Array(prefix.length + body.length);
  signed.set(prefix);
  signed.set(body, prefix.length);
  const algorithm = { name: "HMAC", hash: "SHA-256" };
  const key = await crypto.subtle.importKey("raw", encoder.encode(secret), algorithm, false, ["sign"]);
  const mac = new Uint8Array(await crypto.subtle.sign("HMAC", key, signed));
  return Array.from(mac, (byte) => byte.toString(16).padStart(2, "0")).join("");
}

function equalInConstantTime(a: string, b: string): boolean {
  if (a.length !== b.length) {
    return false;
  }
  let difference = 0;
  for (let i = 0; i < a.length; i++) {
    difference |= a.charCodeAt(i) ^ b.charCodeAt(i);
  }
  return difference === 0;
}
