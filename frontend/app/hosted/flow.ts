import type { CSSProperties } from "react";
import type { FormField, LoginCompletion } from "~/gen/emailauthn/hosted/v1/login_service_pb";

const hex = /^#[0-9a-f]{6}$/i;

export function brandStyle(
  color: string | undefined,
  textColor: string | undefined,
): CSSProperties | undefined {
  if (!color || !textColor || !hex.test(color) || !hex.test(textColor)) return undefined;
  return {
    "--wa-color-brand-fill-loud": color,
    "--wa-color-brand-border-loud": color,
    "--wa-color-brand-on-loud": textColor,
  } as CSSProperties;
}

export type Departure =
  | { kind: "redirect"; uri: string }
  | { kind: "post"; action: string; fields: FormField[] }
  | { kind: "refused" }
  | { kind: "none" };

function web(uri: string): boolean {
  try {
    const { protocol } = new URL(uri);
    return protocol === "https:" || protocol === "http:";
  } catch {
    return false;
  }
}

function followable(uri: string): boolean {
  try {
    return web(uri) || new URL(uri).protocol.includes(".");
  } catch {
    return false;
  }
}

export function departureOf(
  completion: Pick<LoginCompletion, "redirectUri" | "formAction" | "formFields"> | undefined,
): Departure {
  if (!completion) return { kind: "none" };
  const { redirectUri, formAction, formFields } = completion;
  if (formAction !== "") {
    return web(formAction)
      ? { kind: "post", action: formAction, fields: formFields }
      : { kind: "refused" };
  }
  if (redirectUri === "") return { kind: "none" };
  return followable(redirectUri) ? { kind: "redirect", uri: redirectUri } : { kind: "refused" };
}
