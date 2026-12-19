import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import { useMutation } from "@connectrpc/connect-query";
import { useState, type ReactNode } from "react";
import { errorMetadata, errorReason } from "~/api/transport";
import { roleLabels, useProject, useRefresh } from "~/dashboard/context";
import { MemberRole } from "~/gen/emailauthn/admin/v1/member_pb";
import { MemberService } from "~/gen/emailauthn/admin/v1/member_service_pb";
import { FormDialog } from "~/ui/FormDialog";
import { Failure } from "~/ui/Failure";
import { FieldHint } from "~/ui/FieldHint";
import { inputValue } from "~/ui/form";
import { toast } from "~/ui/toast";

const roleSummaries: [MemberRole, string][] = [
  [MemberRole.OWNER, "everything, including owners and deleting the project"],
  [MemberRole.ADMIN, "settings, the email provider, the design, abuse rules, and the team"],
  [MemberRole.DEVELOPER, "API keys, webhooks, OpenID Connect clients, and users"],
  [MemberRole.VIEWER, "reads everything except secrets and captured emails"],
];

function hasNoAccount(error: unknown): boolean {
  return errorReason(error) === "NOT_FOUND" && errorMetadata(error, "missing") === "account";
}

export function grantableRoles(isOwner: boolean): [MemberRole, string][] {
  return roleSummaries.filter(([value]) => isOwner || value !== MemberRole.OWNER);
}

export function useAddMember(): { open: () => void; dialog: ReactNode } {
  const { project, isOwner } = useProject();
  const refresh = useRefresh();
  const [adding, setAdding] = useState(false);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState(MemberRole.DEVELOPER);
  const grantable = grantableRoles(isOwner);

  const added = () => {
    setAdding(false);
    setEmail("");
    setRole(MemberRole.DEVELOPER);
  };
  const invite = useMutation(MemberService.method.createInvitation, {
    onSuccess: async (response) => {
      await refresh();
      added();
      toast.success(`Invited ${response.invitation?.email}. The invitation lasts 7 days.`);
    },
  });
  const add = useMutation(MemberService.method.createMember, {
    onSuccess: async (response) => {
      await refresh();
      added();
      const member = response.member;
      if (member) toast.success(`${member.email} joined as ${roleLabels[member.role]}.`);
    },
    onError: (error) => {
      if (hasNoAccount(error)) invite.mutate({ parent: project.name, invitation: { email, role } });
    },
  });

  const submit = () => {
    invite.reset();
    add.mutate({ parent: project.name, member: { email, role } });
  };
  const open = () => {
    add.reset();
    invite.reset();
    setAdding(true);
  };
  const addError = invite.error ?? (hasNoAccount(add.error) ? null : add.error);
  const alreadyMember =
    errorReason(addError) === "ALREADY_EXISTS"
      ? "This address is already a member of this project."
      : undefined;

  return {
    open,
    dialog: (
      <FormDialog
        label="Add member"
        open={adding}
        submitLabel="Add member"
        pending={add.isPending || invite.isPending}
        onSubmit={submit}
        onClose={() => setAdding(false)}
      >
        <wa-input
          label="Email"
          type="email"
          required
          autocomplete="off"
          placeholder="teammate@example.com"
          value={email}
          onInput={(event) => {
            setEmail(inputValue(event));
            add.reset();
            invite.reset();
          }}
        >
          <FieldHint error={alreadyMember} />
        </wa-input>
        <wa-radio-group
          label="Role"
          value={String(role)}
          onChange={(event) => setRole(Number(inputValue(event)) as MemberRole)}
        >
          {grantable.map(([value, summary]) => (
            <wa-radio key={value} value={String(value)}>
              {roleLabels[value]}: {summary}
            </wa-radio>
          ))}
        </wa-radio-group>
        <p className="text-sm text-pretty text-quiet">
          An account that already signs in to this instance with that address joins right away, with
          no email. Any other address is emailed an invitation that lasts 7 days, and joins by
          signing in with it.
        </p>
        {!alreadyMember && <Failure error={addError} />}
      </FormDialog>
    ),
  };
}
