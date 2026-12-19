import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { EventType, WebhookSignatureError, sessionName, userName, verifyWebhook } from "../src/index.js";
import vectors from "./vectors.json" with { type: "json" };

const { secret, header, body, timestamp, headerFromOtherSecret } = vectors.webhook;
const [unix = "", signature = ""] = header.replace(/^t=/, "").split(",v1=");
const [, otherSignature = ""] = headerFromOtherSecret.split(",v1=");

async function sign(key: string, seconds: number, payload: string): Promise<string> {
  const encoder = new TextEncoder();
  const imported = await crypto.subtle.importKey("raw", encoder.encode(key), { name: "HMAC", hash: "SHA-256" }, false, [
    "sign",
  ]);
  const mac = await crypto.subtle.sign("HMAC", imported, encoder.encode(`${seconds}.${payload}`));
  return `t=${seconds},v1=${Array.from(new Uint8Array(mac), (byte) => byte.toString(16).padStart(2, "0")).join("")}`;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: timestamp * 1000 });
});

afterEach(() => {
  vi.useRealTimers();
});

describe("verifyWebhook", () => {
  test.each([
    ["the backend vector", { secret, signature: header, body }, 0],
    ["a body given as bytes", { secret, signature: header, body: new TextEncoder().encode(body) }, 0],
    ["a body given as an ArrayBuffer", { secret, signature: header, body: new TextEncoder().encode(body).buffer }, 0],
    ["fields in another order", { secret, signature: `v1=${signature}, t=${unix}`, body }, 0],
    ["unknown fields in the header", { secret, signature: `${header},v2=later`, body }, 0],
    ["a match before another v1", { secret, signature: `${header},v1=${otherSignature}`, body }, 0],
    ["a match after another v1", { secret, signature: `${headerFromOtherSecret},v1=${signature}`, body }, 0],
    ["late within the default", { secret, signature: header, body }, 300],
    ["early within the default", { secret, signature: header, body }, -300],
    ["late within a wider tolerance", { secret, signature: header, body, toleranceSeconds: 3600 }, 1800],
  ])("accepts %s", async (_name, options, offsetSeconds) => {
    vi.setSystemTime((timestamp + offsetSeconds) * 1000);
    const event = await verifyWebhook(options);
    expect(event.type).toBe(EventType.SESSION_CREATED);
    expect(event.project).toBe(`projects/${vectors.project}`);
    expect(event.endUser).toBe(userName(vectors.project, vectors.user));
    expect(event.user?.name).toBe(userName(vectors.project, vectors.user));
    expect(event.session?.name).toBe(sessionName(vectors.project, vectors.user, vectors.session));
    expect(event.user?.metadata).toEqual({ plan: "pro" });
    expect(event.createTime && timestampDate(event.createTime).toISOString()).toBe("2026-01-01T00:00:00.000Z");
  });

  test.each([
    ["late beyond the default", { secret, signature: header, body }, 301],
    ["early beyond the default", { secret, signature: header, body }, -301],
    ["late beyond a tighter tolerance", { secret, signature: header, body, toleranceSeconds: 60 }, 120],
    ["a tolerance that is not a number", { secret, signature: header, body, toleranceSeconds: NaN }, 86_400],
    ["another secret", { secret: "whsec_another_secret", signature: header, body }, 0],
    ["a header signed by another secret", { secret, signature: headerFromOtherSecret, body }, 0],
    [
      "two v1, neither matching",
      { secret, signature: `${headerFromOtherSecret},v1=${signature.slice(0, 32)}`, body },
      0,
    ],
    ["a signature that is not ASCII", { secret, signature: `t=${unix},v1=${"é".repeat(64)}`, body }, 0],
    ["a changed body", { secret, signature: header, body: `${body} ` }, 0],
    ["a changed timestamp", { secret, signature: `t=${Number(unix) + 1},v1=${signature}`, body }, 0],
    ["a padded timestamp", { secret, signature: `t=0${unix},v1=${signature}`, body }, 0],
    ["an uppercase signature", { secret, signature: `t=${unix},v1=${signature.toUpperCase()}`, body }, 0],
    ["a truncated signature", { secret, signature: `t=${unix},v1=${signature.slice(0, 32)}`, body }, 0],
    ["no signature", { secret, signature: `t=${unix}`, body }, 0],
    ["no timestamp", { secret, signature: `v1=${signature}`, body }, 0],
    ["an empty header", { secret, signature: "", body }, 0],
    ["a missing header", { secret, signature: null, body }, 0],
  ])("rejects %s", async (_name, options, offsetSeconds) => {
    vi.setSystemTime((timestamp + offsetSeconds) * 1000);
    await expect(verifyWebhook(options)).rejects.toBeInstanceOf(WebhookSignatureError);
  });

  test("refuses an empty secret", async () => {
    await expect(verifyWebhook({ secret: "", signature: header, body })).rejects.toBeInstanceOf(TypeError);
  });

  test("signs like the backend", async () => {
    expect(await sign(secret, timestamp, body)).toBe(header);
  });

  test("reads an event from a newer server", async () => {
    const payload = `{"name":"events/1","type":"EVENT_TYPE_FROM_THE_FUTURE","futureField":{"a":1},"email":"ada@example.com"}`;
    const event = await verifyWebhook({ secret, signature: await sign(secret, timestamp, payload), body: payload });
    expect(event.type).toBe(EventType.UNSPECIFIED);
    expect(event.email).toBe("ada@example.com");
  });

  test("fails to parse a signed body that is not an event", async () => {
    const payload = "not json";
    const failure = await verifyWebhook({
      secret,
      signature: await sign(secret, timestamp, payload),
      body: payload,
    }).then(
      () => undefined,
      (reason: unknown) => reason,
    );
    expect(failure).toBeInstanceOf(Error);
    expect(failure).not.toBeInstanceOf(WebhookSignatureError);
  });
});
