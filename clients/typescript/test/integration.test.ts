import { describe, expect, test } from "vitest";
import {
  EmailDelivery,
  ErrorReason,
  FlowIntent,
  createClient,
  createTokenVerifier,
  parseSessionName,
  reasonOf,
  sessionName,
  userName,
} from "../src/index.js";

const apiKey = process.env.EMAILAUTHN_API_KEY ?? "";
const issuer = process.env.EMAILAUTHN_ISSUER ?? "";
const baseUrl = process.env.EMAILAUTHN_BASE_URL ?? "";
const publishableKey = process.env.EMAILAUTHN_PUBLISHABLE_KEY;

describe.skipIf(!apiKey || !baseUrl || !issuer)("a round trip against a real server", () => {
  const client = createClient({ apiKey, baseUrl });
  const email = `sdk-js-${crypto.randomUUID().slice(0, 12)}@example.com`;
  const createFlow = () =>
    client.flows.createFlow({
      intent: FlowIntent.SIGN_IN,
      email,
      sendEmail: { delivery: EmailDelivery.RETURNED },
    });

  test("code, local verification, refresh, revoke, link", async () => {
    const verifier = createTokenVerifier({ issuer });
    const created = await createFlow();
    const name = created.flow?.name ?? "";
    const advance = (code: string) =>
      client.flows.advanceFlow({
        name,
        flowToken: created.flowToken,
        action: { case: "input", value: { input: { case: "emailCode", value: code } } },
      });

    const wrong = created.code === "000000" ? "000001" : "000000";
    const failure = await advance(wrong).then(
      () => undefined,
      (reason: unknown) => reason,
    );
    expect(reasonOf(failure)).toBe(ErrorReason.CODE_INCORRECT);

    const { result } = await advance(created.code);
    if (!result) {
      throw new Error("the flow did not complete after the code; the test project must allow sign-in by email alone");
    }
    expect(result.userCreated).toBe(true);
    expect(result.user?.email).toBe(email);

    const claims = await verifier.verify(result.accessToken);
    expect(userName(verifier.project, claims.sub)).toBe(result.user?.name);
    expect(sessionName(verifier.project, claims.sub, claims.sid)).toBe(result.session?.name);
    expect(parseSessionName(result.session?.name ?? "")).toEqual({
      project: verifier.project,
      user: claims.sub,
      session: claims.sid,
    });
    expect(claims.email).toBe(email);
    expect(claims.email_verified).toBe(true);

    const refreshed = await client.sessions.refreshSession({ refreshToken: result.refreshToken });
    expect(refreshed.refreshToken).not.toBe(result.refreshToken);
    await verifier.verify(refreshed.accessToken);

    const revoked = await client.sessions.revokeSession({
      target: { case: "refreshToken", value: refreshed.refreshToken },
    });
    expect(revoked.session?.revokeTime).toBeDefined();
    const afterRevoke = await client.sessions.refreshSession({ refreshToken: refreshed.refreshToken }).then(
      () => undefined,
      (reason: unknown) => reason,
    );
    expect(reasonOf(afterRevoke)).toBe(ErrorReason.SESSION_REVOKED);

    const linked = await createFlow();
    if (linked.link) {
      const byLink = await client.flows.verifyEmailLink({
        linkToken: new URL(linked.link).searchParams.get("token") ?? "",
        flow: linked.flow?.name ?? "",
      });
      expect(byLink.result?.userCreated).toBe(false);
      expect(byLink.result?.user?.name).toBe(result.user?.name);
    }

    if (publishableKey) {
      const publishable = createClient({ apiKey: publishableKey, baseUrl });
      const refused = await publishable.users.getUser({ name: result.user?.name ?? "" }).then(
        () => undefined,
        (reason: unknown) => reason,
      );
      expect(reasonOf(refused)).toBe(ErrorReason.SECRET_KEY_REQUIRED);
    }
  });
});
