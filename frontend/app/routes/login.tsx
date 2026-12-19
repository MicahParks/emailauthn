import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/spinner/spinner.js";
import type { ProjectConfig as SignInConfig, Strings } from "@micahparks/emailauthn-web/core";
import { faTerminal } from "@fortawesome/sharp-regular-svg-icons/faTerminal";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import { isUnauthenticated } from "~/api/transport";
import { useAccount, useInstance } from "~/dashboard/context";
import { dashboardBackend, dashboardSignInConfig } from "~/dashboard/signInBackend";
import { SignIn } from "~/signin/SignIn";
import { Logo } from "~/ui/Logo";
import { SchemeToggle } from "~/ui/SchemeToggle";

export function meta() {
  return [{ title: "Sign in — EmailAuthn" }];
}

function safeNext(raw: string | null): string {
  return raw && raw.startsWith("/") && !raw.startsWith("//") ? raw : "/dashboard";
}

const instanceStrings: Partial<Strings> = {
  emailIntro: "To this EmailAuthn instance.",
  emailIntroLink: "To this EmailAuthn instance.",
  emailIntroPassword: "To this EmailAuthn instance.",
};

const localStrings: Partial<Strings> = {
  emailSubmit: "Get a code",
  emailSubmitLink: "Get a link",
  codeIntro: "If {email} can sign in, a code is in the server's log. Enter it here.",
  codeIntroLink:
    "If {email} can sign in, a code is in the server's log. Enter it here, or open the link logged with it.",
  codeResend: "Get a new code",
  codeResent: "Logged. Use the newest code: the earlier one no longer works.",
};

export default function Login() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const client = useQueryClient();
  const instance = useInstance();
  const account = useAccount();
  const next = safeNext(params.get("next"));
  const [landing] = useState(() => params.has("token"));
  const [step, setStep] = useState("");

  const info = instance.data?.instance;
  const local = info?.localMode;
  const config = useMemo(() => info && dashboardSignInConfig(info.signInConfig), [info]);
  const shape = JSON.stringify(config);
  const backend = useMemo(
    () => (shape === undefined ? undefined : dashboardBackend(JSON.parse(shape) as SignInConfig)),
    [shape],
  );
  const strings = useMemo(() => ({ ...instanceStrings, ...(local && localStrings) }), [local]);

  const signedOut = isUnauthenticated(account.error);
  useEffect(() => {
    if (signedOut) client.removeQueries({ type: "inactive" });
  }, [signedOut, client]);

  const signedIn = account.isSuccess;
  useEffect(() => {
    if (signedIn && !landing && (step === "" || step === "email")) {
      void navigate(next, { replace: true });
    }
  }, [signedIn, landing, step, navigate, next]);

  return (
    <main className="relative flex min-h-dvh flex-col items-center justify-center bg-lowered px-4 py-10">
      <SchemeToggle className="absolute top-4 right-4" />
      <Link to="/" className="mb-8 text-xl" aria-label="EmailAuthn home">
        <Logo />
      </Link>
      <div className="flex w-full max-w-sm flex-col gap-4 bg-raised p-6 shadow-hard-s line sm:p-8">
        {local && (
          <wa-callout variant="warning" size="s">
            <FontAwesomeIcon slot="icon" icon={faTerminal} />
            <strong className="font-medium">Local mode:</strong> the sign-in code is not emailed. It
            is written to the terminal, in the server's log.
          </wa-callout>
        )}
        {backend ? (
          <SignIn
            backend={backend}
            strings={strings}
            email={local?.adminEmail ?? ""}
            onStep={setStep}
            onSignIn={() => {
              client.clear();
              void navigate(next, { replace: true });
            }}
          />
        ) : (
          <div className="flex items-center gap-3" role="status">
            <wa-spinner />
            <span>Loading…</span>
          </div>
        )}
        {step === "email" && (
          <p className="text-sm text-pretty text-quiet">
            Sign-in is for this instance's admins, its accounts, and invited addresses. If you were
            invited, use the address the invitation was sent to.
          </p>
        )}
      </div>
    </main>
  );
}
