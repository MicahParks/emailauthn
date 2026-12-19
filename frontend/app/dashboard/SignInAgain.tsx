import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import type { ReactNode } from "react";
import { errorMessage, errorMetadata, errorReason } from "~/api/transport";
import { plural } from "~/data/format";
import { useSignOut } from "./context";
import { ACCOUNT_PATH } from "./nav";

const DEFAULT_WINDOW_MINUTES = 10;

export function isStaleSignIn(error: unknown): boolean {
  return errorReason(error) === "REAUTHENTICATION_REQUIRED";
}

function SignInAgainNotice({ error, children }: { error: unknown; children: ReactNode }) {
  const minutes =
    Math.round(Number(errorMetadata(error, "max_age_seconds")) / 60) || DEFAULT_WINDOW_MINUTES;
  const secondStep = errorMetadata(error, "required_aal") === "2";
  return (
    <wa-callout variant="warning" size="s" role="alert">
      <strong className="font-medium">Sign in again first.</strong> {children} only within{" "}
      {plural(minutes, "minute")} of signing in
      {secondStep && " with your authenticator app's code or a recovery code"}, so a browser left
      open cannot do it.
    </wa-callout>
  );
}

export function SignInFailure({
  error,
  action,
  refusals,
}: {
  error: unknown;
  action: string;
  refusals?: Record<string, string>;
}) {
  if (!error) return null;
  if (isStaleSignIn(error)) return <SignInAgainNotice error={error}>{action}</SignInAgainNotice>;
  return (
    <wa-callout variant="danger" size="s" role="alert">
      {refusals?.[errorReason(error)] ?? errorMessage(error)}
    </wa-callout>
  );
}

function takeLostFocus(button: HTMLElement | null) {
  if (!button) return;
  requestAnimationFrame(() => {
    if (document.activeElement === document.body) button.focus();
  });
}

export function SignInAgainButton({
  next = ACCOUNT_PATH,
  footer = true,
}: {
  next?: string;
  footer?: boolean;
}) {
  const signOut = useSignOut(next);
  return (
    <wa-button
      ref={takeLostFocus}
      slot={footer ? "footer" : undefined}
      variant="brand"
      loading={signOut.isPending}
      onClick={() => signOut.mutate({})}
    >
      Sign in again
    </wa-button>
  );
}
