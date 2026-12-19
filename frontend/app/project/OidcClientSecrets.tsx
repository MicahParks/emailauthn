import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useMutation } from "@connectrpc/connect-query";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useEffect, useState } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import type { OidcClient, OidcClientSecret } from "~/gen/emailauthn/admin/v1/oidc_client_pb";
import { OidcClientService } from "~/gen/emailauthn/admin/v1/oidc_client_service_pb";
import { Code } from "~/ui/Code";
import { Confirm } from "~/ui/Confirm";
import { CopyValue } from "~/ui/CopyValue";
import { Section } from "~/ui/Page";
import { SecretReveal } from "~/ui/SecretReveal";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

const MOST_SECRETS = 2;

const firstSecrets = new Map<string, string>();

export function holdFirstSecret(client: OidcClient, secret: string) {
  firstSecrets.set(client.name, secret);
}

export function OidcClientSecrets({ client }: { client: OidcClient }) {
  const { canDevelop } = useProject();
  const refresh = useRefresh();
  const [first] = useState(() => firstSecrets.get(client.name) ?? "");
  const [shown, setShown] = useState(first);
  useEffect(() => void firstSecrets.delete(client.name), [client.name]);
  const [deleting, setDeleting] = useState<OidcClientSecret | null>(null);
  const add = useMutation(OidcClientService.method.createOidcClientSecret, {
    onSuccess: async (response) => {
      await refresh();
      setShown(response.secret?.secret ?? "");
    },
    onError: (error) => toast.error(error),
  });
  const remove = useMutation(OidcClientService.method.deleteOidcClientSecret, {
    onSuccess: async () => {
      await refresh();
      setDeleting(null);
      toast.success("Secret deleted.");
    },
    onError: (error) => toast.error(error),
  });
  const full = client.secrets.length >= MOST_SECRETS;
  const only = client.secrets.length === 1;

  return (
    <Section
      title="Client secrets"
      description={
        full
          ? "This client holds two secrets, the most it can. Once nothing uses the older one, delete it."
          : "To replace a secret without downtime, add a second, move the application to it, then delete the first. Both work in between."
      }
      flush
      actions={
        canDevelop && (
          <wa-button
            size="s"
            appearance="outlined"
            disabled={full}
            loading={add.isPending}
            onClick={() => add.mutate({ parent: client.name })}
          >
            <FontAwesomeIcon slot="start" icon={faPlus} />
            New secret
          </wa-button>
        )
      }
    >
      <Table label="Client secrets">
        <thead>
          <tr>
            <Th>Secret</Th>
            <Th>Created</Th>
            <Th>Last used</Th>
            <ThActions />
          </tr>
        </thead>
        <tbody>
          {client.secrets.map((secret) => (
            <Row key={secret.name}>
              <Td>
                <Code>ea_cs_…{secret.hint}</Code>
              </Td>
              <Td>
                <Time value={secret.createTime} />
              </Td>
              <Td>
                <Time value={secret.lastUseTime} fallback="Never" />
              </Td>
              <Td className="text-right">
                {canDevelop && !only && (
                  <wa-button
                    size="s"
                    variant="danger"
                    appearance="outlined"
                    onClick={() => setDeleting(secret)}
                  >
                    Delete
                    <span className="sr-only"> the secret ending in {secret.hint}</span>
                  </wa-button>
                )}
              </Td>
            </Row>
          ))}
        </tbody>
      </Table>

      <SecretReveal
        open={shown !== ""}
        title={first !== "" && shown === first ? "Your client secret" : "Your new client secret"}
        label="client secret"
        secret={shown}
        onClose={() => setShown("")}
      >
        <div className="flex flex-col items-start gap-1.5 text-sm">
          <span className="text-quiet">Give it to {client.displayName} with this client ID.</span>
          <CopyValue value={client.clientId} label="client ID" />
        </div>
      </SecretReveal>
      <Confirm
        open={deleting !== null}
        title="Delete this secret?"
        confirmLabel="Delete secret"
        danger
        pending={remove.isPending}
        onConfirm={() => deleting && remove.mutate({ name: deleting.name })}
        onClose={() => setDeleting(null)}
      >
        The secret ending in <code className="font-mono">{deleting?.hint}</code> stops working at
        once. Anything still using it can no longer exchange codes or refresh tokens for{" "}
        <strong className="font-medium">{client.displayName}</strong>.
      </Confirm>
    </Section>
  );
}
