import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { useMutation } from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { errorMessage, errorReason, isDenied } from "~/api/transport";
import { AccountService } from "~/gen/emailauthn/dashboard/v1/account_service_pb";
import { Confirm } from "~/ui/Confirm";
import { Section } from "~/ui/Page";
import { EnvVar } from "./EnvVar";

function DeleteRefused({ error, email }: { error: unknown; email: string }) {
  if (errorReason(error) === "LAST_OWNER") {
    return (
      <>
        This is the instance's only instance admin, and an instance keeps at least one. Add another
        address to <EnvVar>EMAILAUTHN_ADMINS</EnvVar> and restart the instance first.
      </>
    );
  }
  if (isDenied(error)) {
    return (
      <>
        <EnvVar>EMAILAUTHN_ADMINS</EnvVar> names {email}, which makes this account an instance
        admin. Take the address out of it and restart the instance, then delete the account.
      </>
    );
  }
  return errorMessage(error);
}

export function DeleteAccount({ email, instanceAdmin }: { email: string; instanceAdmin: boolean }) {
  const client = useQueryClient();
  const [deleting, setDeleting] = useState(false);
  const remove = useMutation(AccountService.method.deleteAccount, {
    onSuccess: () => {
      client.clear();
      window.location.assign("/");
    },
  });
  const openDelete = () => {
    remove.reset();
    setDeleting(true);
  };

  return (
    <>
      <Section
        title="Delete account"
        description="Deletes your account and removes you from every project. The projects stay, with their other members."
      >
        {instanceAdmin ? (
          <p className="max-w-2xl text-sm text-pretty">
            An instance admin's account cannot be deleted: <EnvVar>EMAILAUTHN_ADMINS</EnvVar> names{" "}
            <span className="wrap-anywhere">{email}</span>. Take the address out of that variable
            and restart the instance. This account is then an ordinary one, and you can delete it
            here.
          </p>
        ) : (
          <wa-button appearance="outlined" variant="danger" onClick={openDelete}>
            Delete account
          </wa-button>
        )}
      </Section>

      <Confirm
        open={deleting}
        title="Delete your account?"
        confirmLabel="Delete account"
        danger
        typeToConfirm={email}
        pending={remove.isPending}
        onConfirm={() => remove.mutate({})}
        onClose={() => setDeleting(false)}
      >
        <p>
          The account <strong className="font-medium">{email}</strong> and its memberships are
          deleted, and you are signed out. This cannot be undone.
        </p>
        {remove.error && (
          <wa-callout variant="danger" size="s" className="mt-4" role="alert">
            <DeleteRefused error={remove.error} email={email} />
          </wa-callout>
        )}
      </Confirm>
    </>
  );
}
