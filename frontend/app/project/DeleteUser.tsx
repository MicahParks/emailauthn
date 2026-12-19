import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/checkbox/checkbox.js";
import { useMutation } from "@connectrpc/connect-query";
import { faTrash } from "@fortawesome/sharp-regular-svg-icons/faTrash";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { useNavigate } from "react-router";
import { useProject, useRefresh } from "~/dashboard/context";
import { ProjectUserService } from "~/gen/emailauthn/admin/v1/user_service_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { Confirm } from "~/ui/Confirm";
import { inputChecked } from "~/ui/form";
import { Section } from "~/ui/Page";
import { toast } from "~/ui/toast";

export function DeleteUser({ user }: { user: User }) {
  const { canDevelop } = useProject();
  const navigate = useNavigate();
  const refresh = useRefresh();
  const [deleting, setDeleting] = useState(false);
  const [redact, setRedact] = useState(false);
  const email = user.email;
  const remove = useMutation(ProjectUserService.method.deleteProjectUser, {
    onSuccess: async () => {
      await navigate("../users");
      await refresh();
      toast.success(`${email} deleted.`);
    },
    onError: (error) => toast.error(error),
  });

  return (
    <>
      {canDevelop && (
        <Section
          title="Delete user"
          description={`Removes ${email} from this project, with their addresses, credentials, sessions, and emails. The security log keeps their events.`}
        >
          <wa-button variant="danger" appearance="outlined" onClick={() => setDeleting(true)}>
            <FontAwesomeIcon slot="start" icon={faTrash} />
            Delete user
          </wa-button>
        </Section>
      )}
      <Confirm
        open={deleting}
        title="Delete this user?"
        confirmLabel="Delete user"
        danger
        typeToConfirm={email}
        pending={remove.isPending}
        onConfirm={() => remove.mutate({ name: user.name, redactEvents: redact })}
        onClose={() => {
          setDeleting(false);
          setRedact(false);
        }}
      >
        <p>
          This deletes <strong className="font-medium">{email}</strong> with their addresses,
          credentials, sessions, and emails. It cannot be undone. If they sign in again they become
          a new user with a new ID.
        </p>
        <p className="mt-3">
          The security log keeps the events that name them, so the history of this project still
          reads.
        </p>
        <wa-checkbox
          className="mt-4"
          checked={redact}
          hint="Replaces their addresses with [redacted] on those events. The events stay."
          onChange={(event) => setRedact(inputChecked(event))}
        >
          Also redact them in the security log
        </wa-checkbox>
      </Confirm>
    </>
  );
}
