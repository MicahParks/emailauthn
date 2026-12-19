import "@micahparks/emailauthn-web";
import type { EmailauthnSignInElement } from "@micahparks/emailauthn-web";
import type { FlowBackend, Strings } from "@micahparks/emailauthn-web/core";
import { useSyncExternalStore, type DetailedHTMLProps, type HTMLAttributes } from "react";

type SignInAttributes = DetailedHTMLProps<
  HTMLAttributes<EmailauthnSignInElement>,
  EmailauthnSignInElement
> & {
  backend: FlowBackend;
  strings?: Partial<Strings>;
  email?: string | undefined;
  locale?: string | undefined;
  layout?: "bare";
  "color-scheme"?: "light" | "dark";
  "heading-level"?: "1";
  "onemailauthn-step"?: (event: CustomEvent<{ step: string }>) => void;
  "onemailauthn-sign-in"?: (event: CustomEvent<unknown>) => void;
};

declare module "react" {
  namespace JSX {
    interface IntrinsicElements {
      "emailauthn-sign-in": SignInAttributes;
    }
  }
}

function watchScheme(changed: () => void): () => void {
  const observer = new MutationObserver(changed);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
  return () => observer.disconnect();
}

function pageScheme(): "light" | "dark" {
  return document.documentElement.classList.contains("wa-dark") ? "dark" : "light";
}

export function SignIn({
  backend,
  strings,
  email,
  locale,
  onStep,
  onSignIn,
}: {
  backend: FlowBackend;
  strings?: Partial<Strings>;
  email?: string;
  locale?: string;
  onStep?: (step: string, element: EmailauthnSignInElement) => void;
  onSignIn?: () => void;
}) {
  const scheme = useSyncExternalStore(watchScheme, pageScheme);
  return (
    <emailauthn-sign-in
      backend={backend}
      color-scheme={scheme}
      strings={strings ?? {}}
      email={email || undefined}
      locale={locale}
      layout="bare"
      heading-level="1"
      autoFocus
      onemailauthn-step={(event) => onStep?.(event.detail.step, event.currentTarget as never)}
      onemailauthn-sign-in={() => onSignIn?.()}
    />
  );
}
