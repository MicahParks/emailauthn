import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faKey } from "@fortawesome/sharp-regular-svg-icons/faKey";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { useInstanceUrls, useProject, useRefresh } from "~/dashboard/context";
import { ApiKeyKind, type ApiKey } from "~/gen/emailauthn/admin/v1/api_key_pb";
import { ApiKeyService } from "~/gen/emailauthn/admin/v1/api_key_service_pb";
import { ProjectService } from "~/gen/emailauthn/admin/v1/project_service_pb";
import { NewKey } from "~/project/NewKey";
import { RenameKey } from "~/project/RenameKey";
import { PAGE_DOCS } from "~/site";
import { Code } from "~/ui/Code";
import { Confirm } from "~/ui/Confirm";
import { CopyValue } from "~/ui/CopyValue";
import { useChangedElsewhere } from "~/ui/Failure";
import { inputChecked } from "~/ui/form";
import { ListEditor } from "~/ui/ListEditor";
import { Definition, EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

function creatorText(creator: string): string {
  if (creator === "bootstrap") return "Bootstrap token";
  if (creator === "" || creator.includes("@")) return creator;
  return `Access token: ${creator}`;
}

export default function ProjectKeys() {
  const { project, canDevelop } = useProject();
  const { apiUri } = useInstanceUrls();
  const refresh = useRefresh();
  const [showRevoked, setShowRevoked] = useState(false);
  const [creating, setCreating] = useState(false);
  const [revoking, setRevoking] = useState<ApiKey | null>(null);
  const [renaming, setRenaming] = useState<ApiKey | null>(null);
  const changed = useChangedElsewhere("This project");

  const keys = useQuery(ApiKeyService.method.listApiKeys, { parent: project.name, showRevoked });

  const revoke = useMutation(ApiKeyService.method.revokeApiKey, {
    onSuccess: async () => {
      await refresh();
      setRevoking(null);
      toast.success("Key revoked. It stopped working immediately.");
    },
    onError: (error) => toast.error(error),
  });
  const update = useMutation(ProjectService.method.updateProject, {
    onSuccess: refresh,
    onError: changed.onError,
  });

  const newButton = canDevelop && (
    <wa-button variant="brand" onClick={() => setCreating(true)}>
      <FontAwesomeIcon slot="start" icon={faPlus} />
      New key
    </wa-button>
  );

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.keys}
        title="API keys"
        description="A secret key does everything and stays on your server; a publishable key may ship in a browser or an app."
        actions={newButton}
      />

      <Section
        title="Keys"
        flush
        actions={
          <wa-switch
            size="s"
            checked={showRevoked}
            onChange={(event) => setShowRevoked(inputChecked(event))}
          >
            Show revoked
          </wa-switch>
        }
      >
        <QueryView query={keys}>
          {(data) =>
            data.apiKeys.length === 0 ? (
              <EmptyState icon={faKey} title="No keys yet" action={newButton}>
                Create a secret key to call the API from your backend.
              </EmptyState>
            ) : (
              <Table label="API keys">
                <thead>
                  <tr>
                    <Th>Name</Th>
                    <Th>Key</Th>
                    <Th>Created</Th>
                    <Th>Last used</Th>
                    <ThActions />
                  </tr>
                </thead>
                <tbody>
                  {data.apiKeys.map((key) => (
                    <Row key={key.name}>
                      <Td>
                        <div className="font-medium">{key.displayName}</div>
                        <div className="text-xs text-quiet">{creatorText(key.creator)}</div>
                      </Td>
                      <Td>
                        <div className="flex flex-wrap items-center gap-2">
                          <wa-badge
                            variant={key.kind === ApiKeyKind.SECRET ? "neutral" : "brand"}
                            appearance="filled"
                          >
                            {key.kind === ApiKeyKind.SECRET ? "Secret" : "Publishable"}
                          </wa-badge>
                          {key.kind === ApiKeyKind.PUBLISHABLE && !key.revokeTime ? (
                            <CopyValue value={key.secret} label="publishable key" />
                          ) : (
                            <Code>{key.prefix}…</Code>
                          )}
                        </div>
                      </Td>
                      <Td>
                        <Time value={key.createTime} />
                      </Td>
                      <Td>
                        <Time value={key.lastUseTime} fallback="Never" />
                      </Td>
                      <Td className="text-right">
                        <div className="flex flex-wrap items-center justify-end gap-2">
                          {key.revokeTime && (
                            <wa-badge variant="danger" appearance="outlined">
                              Revoked
                            </wa-badge>
                          )}
                          {canDevelop && (
                            <wa-button
                              size="s"
                              appearance="outlined"
                              onClick={() => setRenaming(key)}
                            >
                              Rename
                            </wa-button>
                          )}
                          {canDevelop && !key.revokeTime && (
                            <wa-button
                              size="s"
                              appearance="outlined"
                              variant="danger"
                              onClick={() => setRevoking(key)}
                            >
                              Revoke
                            </wa-button>
                          )}
                        </div>
                      </Td>
                    </Row>
                  ))}
                </tbody>
              </Table>
            )
          }
        </QueryView>
      </Section>

      {changed.notice}
      <Section
        title="Redirect URIs"
        description="Where a magic link may send the user. The link is one of these with a token added; your page or backend exchanges the token. The first is used when a request names none."
      >
        <ListEditor
          label="Add a redirect URI"
          placeholder="https://app.example.com/auth/callback"
          firstIsDefault
          values={project.redirectUris}
          disabled={!canDevelop}
          pending={update.isPending}
          emptyText="None yet. Without one, emails carry a code and no link."
          onChange={(redirectUris, added) =>
            update.mutate(
              {
                project: { name: project.name, etag: project.etag, redirectUris },
                updateMask: { paths: ["redirect_uris"] },
              },
              { onSuccess: added },
            )
          }
        />
      </Section>

      <Section
        title="Allowed origins"
        description="Websites whose pages may call the API with a publishable key. Native apps send no origin and are not restricted by this list."
      >
        <ListEditor
          label="Add an origin"
          placeholder="https://app.example.com"
          values={project.allowedOrigins}
          disabled={!canDevelop}
          pending={update.isPending}
          emptyText="None yet. A browser cannot use a publishable key until its origin is listed."
          onChange={(allowedOrigins, added) =>
            update.mutate(
              {
                project: { name: project.name, etag: project.etag, allowedOrigins },
                updateMask: { paths: ["allowed_origins"] },
              },
              { onSuccess: added },
            )
          }
        />
      </Section>

      <Section title="Endpoints" description="What your code and your JWT library point at.">
        <dl className="divide-y divide-line">
          <Definition term="API base URL">
            <CopyValue value={apiUri} label="API base URL" />
          </Definition>
          <Definition term="Token issuer">
            <CopyValue value={project.issuer} label="issuer" />
          </Definition>
          <Definition term="JWKS">
            <CopyValue value={project.jwksUri} label="JWKS URL" />
          </Definition>
        </dl>
      </Section>

      <NewKey open={creating} onClose={() => setCreating(false)} />

      <RenameKey apiKey={renaming} onClose={() => setRenaming(null)} />

      <Confirm
        open={revoking !== null}
        title="Revoke this key?"
        confirmLabel="Revoke key"
        danger
        pending={revoke.isPending}
        onConfirm={() => revoking && revoke.mutate({ name: revoking.name })}
        onClose={() => setRevoking(null)}
      >
        <strong className="font-medium">{revoking?.displayName}</strong> stops working at once, and
        anything still using it will fail. This cannot be undone.
      </Confirm>
    </>
  );
}
