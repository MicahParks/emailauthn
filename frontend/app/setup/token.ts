import type { Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";

export const TOKEN_PARAM = "token";

const STORAGE_KEY = "emailauthn-setup-token";

let held: string | undefined;

export function holdToken(token: string): void {
  held = token;
  try {
    sessionStorage.setItem(STORAGE_KEY, token);
  } catch {
    return;
  }
}

export function heldToken(): string {
  if (held === undefined) {
    try {
      held = sessionStorage.getItem(STORAGE_KEY) ?? "";
    } catch {
      held = "";
    }
  }
  return held;
}

export function authorization(): string {
  return `Bearer ${heldToken()}`;
}

const withToken: Interceptor = (next) => (request) => {
  if (heldToken() !== "") request.header.set("Authorization", authorization());
  return next(request);
};

export const transport = createConnectTransport({ baseUrl: "/api", interceptors: [withToken] });
