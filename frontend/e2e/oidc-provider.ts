import { createSign, generateKeyPairSync, randomUUID } from "node:crypto";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";

type Answer = { error: string } | { claims: Record<string, unknown> };

export type Provider = {
  issuer: string;
  clientId: string;
  clientSecret: string;
  answer: (next: Answer) => void;
  close: () => Promise<void>;
};

function base64url(value: object): string {
  return Buffer.from(JSON.stringify(value)).toString("base64url");
}

export async function startProvider(): Promise<Provider> {
  const { publicKey, privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
  const kid = randomUUID();
  const clientId = "e2e-dashboard";
  const clientSecret = randomUUID();
  const codes = new Map<string, { nonce: string; claims: Record<string, unknown> }>();
  let answer: Answer = { claims: { sub: "e2e-subject" } };
  let issuer = "";

  const idToken = (nonce: string, claims: object) => {
    const now = Math.floor(Date.now() / 1000);
    const body = `${base64url({ alg: "RS256", typ: "JWT", kid })}.${base64url({
      iss: issuer,
      aud: clientId,
      iat: now,
      exp: now + 300,
      nonce,
      ...claims,
    })}`;
    return `${body}.${createSign("RSA-SHA256").update(body).sign(privateKey, "base64url")}`;
  };

  const server: Server = createServer((request, response) => {
    const url = new URL(request.url ?? "/", issuer);
    const json = (body: object) => {
      response.writeHead(200, { "Content-Type": "application/json" });
      response.end(JSON.stringify(body));
    };
    if (url.pathname === "/.well-known/openid-configuration") {
      return json({
        issuer,
        authorization_endpoint: `${issuer}/authorize`,
        token_endpoint: `${issuer}/token`,
        jwks_uri: `${issuer}/jwks`,
        token_endpoint_auth_methods_supported: ["client_secret_post"],
      });
    }
    if (url.pathname === "/jwks") {
      return json({
        keys: [{ ...publicKey.export({ format: "jwk" }), kid, alg: "RS256", use: "sig" }],
      });
    }
    if (url.pathname === "/authorize") {
      const back = new URL(url.searchParams.get("redirect_uri") ?? "");
      back.searchParams.set("state", url.searchParams.get("state") ?? "");
      if ("error" in answer) back.searchParams.set("error", answer.error);
      else {
        const code = randomUUID();
        codes.set(code, { nonce: url.searchParams.get("nonce") ?? "", claims: answer.claims });
        back.searchParams.set("code", code);
      }
      response.writeHead(302, { Location: back.toString() });
      return response.end();
    }
    if (url.pathname === "/token" && request.method === "POST") {
      let body = "";
      request.on("data", (chunk: Buffer) => (body += chunk.toString()));
      request.on("end", () => {
        const form = new URLSearchParams(body);
        const issued = codes.get(form.get("code") ?? "");
        if (!issued || form.get("client_secret") !== clientSecret) {
          response.writeHead(400, { "Content-Type": "application/json" });
          return response.end(JSON.stringify({ error: "invalid_grant" }));
        }
        json({
          access_token: randomUUID(),
          token_type: "Bearer",
          id_token: idToken(issued.nonce, issued.claims),
        });
      });
      return;
    }
    response.writeHead(404);
    response.end();
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  issuer = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;

  return {
    issuer,
    clientId,
    clientSecret,
    answer: (next) => {
      answer = next;
    },
    close: () => new Promise((resolve) => server.close(() => resolve())),
  };
}
