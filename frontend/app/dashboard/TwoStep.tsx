import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useMutation } from "@connectrpc/connect-query";
import { useRef, useState } from "react";
import { plural } from "~/data/format";
import { AccountService } from "~/gen/emailauthn/dashboard/v1/account_service_pb";
import { AuthFactor } from "~/gen/emailauthn/v1/flow_pb";
import { MfaMode } from "~/gen/emailauthn/v1/project_config_pb";
import type { TotpEnrollment } from "~/gen/emailauthn/v1/totp_pb";
import type { UserCredentials } from "~/gen/emailauthn/v1/user_pb";
import { ActionRow, Section } from "~/ui/Page";
import { toast } from "~/ui/toast";
import { useInstance, useRefresh } from "./context";
import { EnvVar } from "./EnvVar";
import { isStaleSignIn } from "./SignInAgain";
import { Ask, EnrollDialog, RecoveryCodesDialog } from "./TwoStepDialogs";

type Asking = "app" | "remove" | "codes";

export function TwoStep({
  credentials,
  instanceAdmin,
}: {
  credentials: UserCredentials | undefined;
  instanceAdmin: boolean;
}) {
  const refresh = useRefresh();
  const policy = useInstance().data?.instance?.signInConfig;
  const newCodes = useRef<HTMLElement | null>(null);
  const [asking, setAsking] = useState<Asking | null>(null);
  const [enrollment, setEnrollment] = useState<TotpEnrollment>();
  const [replacing, setReplacing] = useState(false);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[]>([]);

  const mode = policy?.mfa ?? MfaMode.UNSPECIFIED;
  const offered =
    (mode === MfaMode.OPTIONAL || mode === MfaMode.REQUIRED) &&
    (policy?.secondFactors.includes(AuthFactor.TOTP) ?? false);
  const enrolled = credentials?.totpEnrolled ?? false;
  const left = credentials?.recoveryCodesRemaining ?? 0;

  const begin = useMutation(AccountService.method.beginTotpEnrollment);
  const confirm = useMutation(AccountService.method.confirmTotpEnrollment, {
    onSuccess: async (response) => {
      await refresh();
      setAsking(null);
      if (response.recoveryCodes.length === 0) {
        toast.success("Authenticator app replaced. Sign-in asks for the new one's code.");
        return;
      }
      setCodes(response.recoveryCodes);
    },
  });
  const regenerate = useMutation(AccountService.method.regenerateRecoveryCodes, {
    onSuccess: async (response) => {
      await refresh();
      setAsking(null);
      setCodes(response.recoveryCodes);
    },
  });
  const remove = useMutation(AccountService.method.deleteTotpFactor, {
    onSuccess: async () => {
      await refresh();
      setAsking(null);
      toast.success(
        mode === MfaMode.REQUIRED
          ? "Authenticator app removed. Your next sign-in sets one up again."
          : "Authenticator app removed. Sign-in no longer asks for its code.",
      );
    },
  });

  const start = () => {
    confirm.reset();
    setCode("");
    setReplacing(enrolled);
    begin.mutate(
      {},
      {
        onSuccess: (response) => {
          setEnrollment(response.enrollment);
          setAsking("app");
        },
        onError: (error) => {
          if (!isStaleSignIn(error)) return toast.error(error);
          setEnrollment(undefined);
          setAsking("app");
        },
      },
    );
  };
  const ask = (next: Asking) => {
    regenerate.reset();
    remove.reset();
    setAsking(next);
  };

  if (!offered && !enrolled && !instanceAdmin) return null;

  return (
    <Section
      title="Two-step verification"
      description={
        <>
          {mode === MfaMode.REQUIRED
            ? "This instance asks every account for a second step at sign-in: the code from an authenticator app."
            : offered
              ? "A second step at sign-in: after your email, the code from an authenticator app. This instance leaves it up to you."
              : "This instance has two-step verification turned off, so sign-in asks for no second step."}
          {instanceAdmin && (
            <>
              {" "}
              <EnvVar>EMAILAUTHN_ADMIN_MFA</EnvVar> sets whether accounts must, may, or cannot use
              one.
            </>
          )}
        </>
      }
    >
      <ul className="-my-3 divide-y divide-line" aria-label="Two-step verification">
        <ActionRow
          term="Authenticator app"
          actions={
            enrolled ? (
              <>
                {offered && (
                  <wa-button
                    size="s"
                    appearance="outlined"
                    loading={begin.isPending}
                    onClick={start}
                  >
                    <span className="sr-only">Replace the authenticator app</span>
                    <span aria-hidden="true">Replace</span>
                  </wa-button>
                )}
                <wa-button
                  size="s"
                  appearance="outlined"
                  variant="danger"
                  onClick={() => ask("remove")}
                >
                  <span className="sr-only">Remove the authenticator app</span>
                  <span aria-hidden="true">Remove</span>
                </wa-button>
              </>
            ) : (
              offered && (
                <wa-button size="s" appearance="outlined" loading={begin.isPending} onClick={start}>
                  Set up an authenticator app
                </wa-button>
              )
            )
          }
        >
          {enrolled ? (
            <wa-badge variant="success" appearance="filled">
              On
            </wa-badge>
          ) : (
            <span className="text-quiet">Not set up</span>
          )}
        </ActionRow>
        {enrolled && (
          <ActionRow
            term="Recovery codes"
            actions={
              <wa-button
                ref={(button: HTMLElement | null) => {
                  newCodes.current = button;
                }}
                size="s"
                appearance="outlined"
                onClick={() => ask("codes")}
              >
                <span className="sr-only">Get new recovery codes</span>
                <span aria-hidden="true">Get new codes</span>
              </wa-button>
            }
          >
            {left > 0 ? (
              `${plural(left, "code")} left. Each signs you in once without the app.`
            ) : (
              <span className="text-quiet">None left</span>
            )}
          </ActionRow>
        )}
      </ul>

      <EnrollDialog
        open={asking === "app"}
        replacing={replacing}
        enrollment={enrollment}
        code={code}
        beginError={begin.error}
        confirmError={confirm.error}
        starting={begin.isPending}
        confirming={confirm.isPending}
        onCode={setCode}
        onStart={start}
        onConfirm={() => confirm.mutate({ code: code.trim() })}
        onClose={() => setAsking(null)}
        onClosed={() => {
          if (asking === "app") return;
          setEnrollment(undefined);
          setCode("");
        }}
      />

      <Ask
        open={asking === "remove"}
        title="Remove your authenticator app?"
        confirmLabel="Remove authenticator app"
        danger
        error={remove.error}
        pending={remove.isPending}
        stale="An authenticator app is removed"
        onConfirm={() => remove.mutate({})}
        onClose={() => setAsking(null)}
      >
        <p>
          {mode === MfaMode.REQUIRED
            ? "This instance requires two-step verification, so your next sign-in sets up an authenticator app again."
            : "Sign-in stops asking for its code: your email alone signs you in."}{" "}
          Your recovery codes are deleted with it.
        </p>
      </Ask>

      <Ask
        open={asking === "codes"}
        title="Get new recovery codes?"
        confirmLabel="Get new codes"
        error={regenerate.error}
        pending={regenerate.isPending}
        stale="Recovery codes are replaced"
        onConfirm={() => regenerate.mutate({})}
        onClose={() => setAsking(null)}
      >
        <p>
          Ten new codes replace the ones you have now, which stop working. The new codes are shown
          once.
        </p>
      </Ask>

      <RecoveryCodesDialog
        codes={codes}
        onClose={() => setCodes([])}
        onClosed={() => newCodes.current?.focus()}
      />
    </Section>
  );
}
