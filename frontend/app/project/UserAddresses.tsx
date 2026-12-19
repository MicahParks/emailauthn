import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useMutation } from "@connectrpc/connect-query";
import { useState, type ReactNode } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import { ProjectUserService } from "~/gen/emailauthn/admin/v1/user_service_pb";
import { UserEmailSource, type UserEmail } from "~/gen/emailauthn/v1/user_email_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { Confirm } from "~/ui/Confirm";
import { Failure } from "~/ui/Failure";
import { inputValue } from "~/ui/form";
import { FormDialog } from "~/ui/FormDialog";
import { Section } from "~/ui/Page";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

const sources: Partial<Record<UserEmailSource, string>> = {
  [UserEmailSource.SIGN_IN]: "Proven at their first sign-in",
  [UserEmailSource.API]: "Added through the API",
  [UserEmailSource.IMPORT]: "Imported",
  [UserEmailSource.SELF]: "Added by the user",
  [UserEmailSource.SOCIAL]: "From a social provider",
};

function Address({ email, action }: { email: UserEmail; action: ReactNode }) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 py-3">
      <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
        <span className="min-w-0 text-sm font-medium break-all">{email.address}</span>
        <span className="inline-flex flex-wrap items-center gap-1.5">
          {email.primary && (
            <wa-badge variant="brand" appearance="filled">
              Primary
            </wa-badge>
          )}
          <wa-badge variant={email.verifyTime ? "success" : "neutral"} appearance="filled">
            {email.verifyTime ? "Verified" : "Unverified"}
          </wa-badge>
        </span>
      </span>
      <span className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-quiet">
        <span>
          {sources[email.source] ?? "Added"}, <Time value={email.createTime} />
        </span>
        {action}
      </span>
    </li>
  );
}

function ChangeAddress({
  user,
  open,
  onClose,
}: {
  user: User;
  open: boolean;
  onClose: () => void;
}) {
  const refresh = useRefresh();
  const [address, setAddress] = useState("");
  const change = useMutation(ProjectUserService.method.changeProjectUserEmail, {
    onSuccess: async () => {
      await refresh();
      close();
      toast.success("Email address changed.");
    },
  });
  const close = () => {
    setAddress("");
    change.reset();
    onClose();
  };
  return (
    <FormDialog
      label="Change email address"
      open={open}
      submitLabel="Change address"
      pending={change.isPending}
      onSubmit={() => change.mutate({ user: user.name, address })}
      onClose={close}
    >
      <wa-input
        label="New email address"
        type="email"
        required
        autocomplete="off"
        placeholder="user@example.com"
        value={address}
        onInput={(event) => {
          setAddress(inputValue(event));
          change.reset();
        }}
      />
      <p className="text-sm text-pretty text-quiet">
        It replaces <strong className="font-medium break-all text-body">{user.email}</strong>, which
        can no longer sign them in. The user is not asked to prove the new one, so enter only an
        address you know is theirs. Their sessions stay signed in.
      </p>
      <Failure error={change.error} />
    </FormDialog>
  );
}

export function UserAddresses({ user }: { user: User }) {
  const { canDevelop } = useProject();
  const refresh = useRefresh();
  const [changing, setChanging] = useState(false);
  const [removing, setRemoving] = useState<UserEmail | null>(null);
  const remove = useMutation(ProjectUserService.method.deleteProjectUserEmail, {
    onSuccess: async () => {
      await refresh();
      setRemoving(null);
      toast.success("Email address removed.");
    },
    onError: (error) => toast.error(error),
  });
  const action = (email: UserEmail) =>
    email.primary ? (
      <wa-button size="s" appearance="outlined" onClick={() => setChanging(true)}>
        Change
      </wa-button>
    ) : (
      <wa-button size="s" appearance="outlined" variant="danger" onClick={() => setRemoving(email)}>
        <span className="sr-only">Remove {email.address}</span>
        <span aria-hidden="true">Remove</span>
      </wa-button>
    );

  return (
    <Section
      title="Email addresses"
      description="Each address signs this user in. The primary one is the email claim in their tokens."
    >
      <ul className="-my-3 divide-y divide-line" aria-label="Email addresses">
        {user.emails.map((email) => (
          <Address key={email.name} email={email} action={canDevelop && action(email)} />
        ))}
      </ul>
      <ChangeAddress user={user} open={changing} onClose={() => setChanging(false)} />
      <Confirm
        open={removing !== null}
        title="Remove this address?"
        confirmLabel="Remove address"
        danger
        pending={remove.isPending}
        onConfirm={() => removing && remove.mutate({ name: removing.name })}
        onClose={() => setRemoving(null)}
      >
        <strong className="font-medium break-all">{removing?.address}</strong> can no longer sign
        this user in, and is free for another user to take.
      </Confirm>
    </Section>
  );
}
