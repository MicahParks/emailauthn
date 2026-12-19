import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/checkbox/checkbox.js";
import { useMutation } from "@connectrpc/connect-query";
import { useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router";
import { errorReason } from "~/api/transport";
import { useProject, useRefresh } from "~/dashboard/context";
import { plural } from "~/data/format";
import { CredentialReset } from "~/gen/emailauthn/admin/v1/user_pb";
import { ProjectUserService } from "~/gen/emailauthn/admin/v1/user_service_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { Dialog } from "~/ui/Dialog";
import { inputChecked } from "~/ui/form";
import { Failure } from "~/ui/Failure";
import { ActionRow, Section } from "~/ui/Page";
import { toast } from "~/ui/toast";

type Action = {
  reset: CredentialReset;
  button: string;
  title: string;
  consequence: string;
  confirm: string;
  done: string;
  removes: boolean;
};

const REQUIRE_CHANGE: Action = {
  reset: CredentialReset.REQUIRE_PASSWORD_CHANGE,
  button: "Require a change",
  title: "Require a new password?",
  consequence:
    "At their next sign-in, by any method, they must choose a new password before they get in. Use it when a password may be known to someone else.",
  confirm: "Require a change",
  done: "They will be asked for a new password at their next sign-in.",
  removes: false,
};
const REMOVE_PASSWORD: Action = {
  reset: CredentialReset.PASSWORD,
  button: "Remove",
  title: "Remove the password?",
  consequence:
    "They can no longer sign in with a password. They sign in another way, and may set a new one while the project allows passwords.",
  confirm: "Remove password",
  done: "Password removed.",
  removes: true,
};
const REMOVE_PASSKEYS: Action = {
  reset: CredentialReset.PASSKEYS,
  button: "Remove all",
  title: "Remove every passkey?",
  consequence:
    "Each of their passkeys stops working, on every device. They can add new ones after signing in another way.",
  confirm: "Remove passkeys",
  done: "Passkeys removed.",
  removes: true,
};
const REMOVE_TOTP: Action = {
  reset: CredentialReset.TOTP,
  button: "Remove",
  title: "Remove the authenticator app?",
  consequence:
    "Use this when they have lost the device. Sign-in stops asking for its code, and if the project requires a second factor they set one up again at their next sign-in.",
  confirm: "Remove authenticator app",
  done: "Authenticator app removed.",
  removes: true,
};
const REMOVE_RECOVERY_CODES: Action = {
  reset: CredentialReset.RECOVERY_CODES,
  button: "Delete",
  title: "Delete the recovery codes?",
  consequence:
    "The codes they have not used stop working. They can generate a new set once they are signed in.",
  confirm: "Delete recovery codes",
  done: "Recovery codes deleted.",
  removes: true,
};
const UNLINK_SOCIAL: Action = {
  reset: CredentialReset.SOCIAL_IDENTITIES,
  button: "Unlink all",
  title: "Unlink every social account?",
  consequence:
    "None of their social accounts signs them in any more. They can link one again after signing in another way.",
  confirm: "Unlink accounts",
  done: "Social accounts unlinked.",
  removes: true,
};

function ResetDialog({
  action,
  user,
  onClose,
}: {
  action: Action | null;
  user: User;
  onClose: () => void;
}) {
  const refresh = useRefresh();
  const [shown, setShown] = useState(action);
  const [revokeSessions, setRevokeSessions] = useState(false);
  const reset = useMutation(ProjectUserService.method.resetProjectUserCredentials, {
    onSuccess: async (_, variables) => {
      await refresh();
      onClose();
      toast.success(
        variables.revokeSessions
          ? `${shown?.done} They are signed out everywhere.`
          : (shown?.done ?? ""),
      );
    },
  });
  const resetMutation = reset.reset;
  useEffect(() => {
    if (!action) return;
    setShown(action);
    setRevokeSessions(false);
    resetMutation();
  }, [action, resetMutation]);

  const lastWayIn = errorReason(reset.error) === "LAST_SIGN_IN_METHOD";
  const forced = reset.variables?.force ?? false;
  const stuck = lastWayIn && forced;
  let confirm = shown?.confirm;
  if (lastWayIn) confirm = `${shown?.confirm} anyway`;

  return (
    <Dialog label={shown?.title ?? ""} open={action !== null} onClose={onClose}>
      <div className="flex flex-col gap-4 text-sm text-pretty">
        <p>
          <strong className="font-medium break-all">{user.email}</strong>: {shown?.consequence}
        </p>
        {lastWayIn && !stuck && (
          <wa-callout variant="warning" size="s">
            <strong className="font-medium">This is their last way in besides email.</strong>{" "}
            Without it they can sign in only with a code or link sent to their address.
          </wa-callout>
        )}
        {stuck && (
          <wa-callout variant="danger" size="s">
            <strong className="font-medium">This would leave them no way to sign in.</strong> Email
            sign-in is off in this project, and they hold nothing else. Turn on a method under{" "}
            <Link to="../sign-in" className="font-medium underline">
              Sign-in methods
            </Link>{" "}
            first.
          </wa-callout>
        )}
        {!lastWayIn && <Failure error={reset.error} />}
        {!stuck && (
          <wa-checkbox
            checked={revokeSessions}
            hint="Ends every session now. Leave it off to let them stay signed in where they are."
            onChange={(event) => setRevokeSessions(inputChecked(event))}
          >
            Also sign them out everywhere
          </wa-checkbox>
        )}
      </div>
      <wa-button slot="footer" appearance="outlined" onClick={onClose}>
        {stuck ? "Close" : "Cancel"}
      </wa-button>
      {!stuck && (
        <wa-button
          slot="footer"
          variant={shown?.removes ? "danger" : "brand"}
          loading={reset.isPending}
          onClick={() =>
            shown &&
            reset.mutate({
              name: user.name,
              resets: [shown.reset],
              force: lastWayIn,
              revokeSessions,
            })
          }
        >
          {confirm}
        </wa-button>
      )}
    </Dialog>
  );
}

function Credential({
  term,
  children,
  actions,
  onAct,
}: {
  term: string;
  children: ReactNode;
  actions: Action[];
  onAct: (action: Action) => void;
}) {
  const { isAdmin } = useProject();
  return (
    <ActionRow
      term={term}
      actions={
        isAdmin &&
        actions.length > 0 &&
        actions.map((action) => (
          <wa-button
            key={action.reset}
            size="s"
            appearance="outlined"
            variant={action.removes ? "danger" : "neutral"}
            onClick={() => onAct(action)}
          >
            <span className="sr-only">{action.title.replace("?", "")}</span>
            <span aria-hidden="true">{action.button}</span>
          </wa-button>
        ))
      }
    >
      {children}
    </ActionRow>
  );
}

const NONE = <span className="text-quiet">None</span>;

export function UserCredentials({ user }: { user: User }) {
  const [action, setAction] = useState<Action | null>(null);
  const credentials = user.credentials;
  const passkeys = credentials?.passkeyCount ?? 0;
  const codes = credentials?.recoveryCodesRemaining ?? 0;
  const social = credentials?.socialProviders ?? [];
  const mustChange = credentials?.passwordChangeRequired ?? false;

  return (
    <Section
      title="Credentials"
      description="What this user can sign in with. A secret is never shown: you see only that it exists."
    >
      <ul className="-my-3 divide-y divide-line" aria-label="Credentials">
        <Credential
          term="Password"
          actions={
            credentials?.passwordSet
              ? [...(mustChange ? [] : [REQUIRE_CHANGE]), REMOVE_PASSWORD]
              : []
          }
          onAct={setAction}
        >
          {credentials?.passwordSet ? (
            <span className="inline-flex flex-wrap items-center gap-2">
              Set
              {mustChange && (
                <wa-badge variant="warning" appearance="filled">
                  Must change at next sign-in
                </wa-badge>
              )}
            </span>
          ) : (
            NONE
          )}
        </Credential>
        <Credential
          term="Passkeys"
          actions={passkeys > 0 ? [REMOVE_PASSKEYS] : []}
          onAct={setAction}
        >
          {passkeys > 0 ? plural(passkeys, "passkey") : NONE}
        </Credential>
        <Credential
          term="Authenticator app"
          actions={credentials?.totpEnrolled ? [REMOVE_TOTP] : []}
          onAct={setAction}
        >
          {credentials?.totpEnrolled ? "Set up" : NONE}
        </Credential>
        <Credential
          term="Recovery codes"
          actions={codes > 0 ? [REMOVE_RECOVERY_CODES] : []}
          onAct={setAction}
        >
          {codes > 0 ? `${codes} unused` : NONE}
        </Credential>
        <Credential
          term="Social accounts"
          actions={social.length > 0 ? [UNLINK_SOCIAL] : []}
          onAct={setAction}
        >
          {social.length > 0 ? (
            <span className="inline-flex flex-wrap gap-1.5">
              {social.map((provider) => (
                <wa-badge key={provider} variant="neutral" appearance="filled">
                  {provider}
                </wa-badge>
              ))}
            </span>
          ) : (
            NONE
          )}
        </Credential>
        <Credential term="Second factor" actions={[]} onAct={setAction}>
          {credentials?.mfaEnrolled ? (
            "Has one this project counts, so every sign-in asks for it."
          ) : (
            <span className="text-quiet">None that this project counts now.</span>
          )}
        </Credential>
      </ul>
      <ResetDialog action={action} user={user} onClose={() => setAction(null)} />
    </Section>
  );
}
