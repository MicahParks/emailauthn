import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faAddressCard } from "@fortawesome/sharp-regular-svg-icons/faAddressCard";
import { useState } from "react";
import { useNavigate, useParams } from "react-router";
import { useProject, useRefresh } from "~/dashboard/context";
import { OidcClientKind, type OidcClient } from "~/gen/emailauthn/admin/v1/oidc_client_pb";
import { OidcClientService } from "~/gen/emailauthn/admin/v1/oidc_client_service_pb";
import { OidcClientAccess } from "~/project/OidcClientAccess";
import { OidcClientLogo } from "~/project/OidcClientLogo";
import { OidcClientSecrets } from "~/project/OidcClientSecrets";
import { PAGE_DOCS } from "~/site";
import { ClientKind } from "~/ui/ClientKind";
import { Confirm } from "~/ui/Confirm";
import { CopyValue } from "~/ui/CopyValue";
import { useChangedElsewhere } from "~/ui/Failure";
import { ListEditor } from "~/ui/ListEditor";
import { OidcClientDialog } from "~/ui/OidcClientDialog";
import { Definition, PageHeader, Section } from "~/ui/Page";
import { ResourcePage } from "~/ui/ResourcePage";
import { Moment } from "~/ui/Time";
import { toast } from "~/ui/toast";

type Fields = Pick<
  OidcClient,
  | "redirectUris"
  | "postLogoutRedirectUris"
  | "allowedGroups"
  | "alwaysReauthenticate"
  | "introspectionAllowed"
>;

function ClientDetail({ client }: { client: OidcClient }) {
  const { project, canDevelop } = useProject();
  const refresh = useRefresh();
  const navigate = useNavigate();
  const [renaming, setRenaming] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const confidential = client.kind === OidcClientKind.CONFIDENTIAL;
  const changed = useChangedElsewhere("This client");
  const update = useMutation(OidcClientService.method.updateOidcClient, {
    onSuccess: refresh,
    onError: changed.onError,
  });
  const remove = useMutation(OidcClientService.method.deleteOidcClient, {
    onSuccess: async () => {
      navigate("../oidc");
      await refresh();
      toast.success(`${client.displayName} deleted.`);
    },
    onError: (error) => {
      setDeleting(false);
      changed.onError(error);
    },
  });
  const save = (fields: Partial<Fields>, path: string, onSuccess?: () => void) =>
    update.mutate(
      {
        oidcClient: { name: client.name, etag: client.etag, ...fields },
        updateMask: { paths: [path] },
      },
      { onSuccess },
    );
  const saving = (update.isPending ? update.variables.oidcClient : {}) as Partial<Fields>;

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.oidc}
        title={client.displayName}
        description={
          confidential
            ? "A confidential client: a server that keeps a secret."
            : "A public client: a browser or native app, PKCE only."
        }
        actions={
          canDevelop && (
            <>
              <wa-button appearance="outlined" onClick={() => setRenaming(true)}>
                Rename
              </wa-button>
              <wa-button variant="danger" appearance="outlined" onClick={() => setDeleting(true)}>
                Delete
              </wa-button>
            </>
          )
        }
      />

      <Section title="Details">
        <dl className="divide-y divide-line">
          <Definition term="Client ID">
            <CopyValue value={client.clientId} label="client ID" />
          </Definition>
          <Definition term="Kind">
            <ClientKind kind={client.kind} />
          </Definition>
          <Definition term="Created">
            <Moment value={client.createTime} />
          </Definition>
        </dl>
      </Section>

      {confidential && <OidcClientSecrets client={client} />}

      {changed.notice}
      <Section
        title="Redirect URIs"
        description="Where the user is sent back with the authorization code. A request must name one of these exactly. Use https, or http on localhost; a native app may use a reverse-DNS scheme such as com.example.app:/callback. Each change is saved as you make it."
      >
        <ListEditor
          label="Add a redirect URI"
          placeholder="https://app.example.com/callback"
          values={client.redirectUris}
          disabled={!canDevelop}
          pending={update.isPending}
          emptyText="None yet. The client cannot sign anyone in until it has one."
          onChange={(redirectUris, added) => save({ redirectUris }, "redirect_uris", added)}
        />
      </Section>

      <Section
        title="Post-logout redirect URIs"
        description="Where the user may be sent after signing out through this client. A logout request must name one of these exactly."
      >
        <ListEditor
          label="Add a post-logout redirect URI"
          placeholder="https://app.example.com/signed-out"
          values={client.postLogoutRedirectUris}
          disabled={!canDevelop}
          pending={update.isPending}
          emptyText="None. After signing out, the user stays on the signed-out page."
          onChange={(postLogoutRedirectUris, added) =>
            save({ postLogoutRedirectUris }, "post_logout_redirect_uris", added)
          }
        />
      </Section>

      <OidcClientAccess
        client={{ ...client, ...saving }}
        pending={update.isPending}
        onSave={save}
      />

      <OidcClientLogo client={client} />

      <OidcClientDialog
        open={renaming}
        client={client}
        parent={project.name}
        onClose={() => setRenaming(false)}
      />
      <Confirm
        open={deleting}
        title="Delete this client?"
        confirmLabel="Delete client"
        danger
        pending={remove.isPending}
        onConfirm={() => remove.mutate({ name: client.name, etag: client.etag })}
        onClose={() => setDeleting(false)}
      >
        <strong className="font-medium">{client.displayName}</strong> can no longer sign users in or
        refresh their tokens. This cannot be undone.
      </Confirm>
    </>
  );
}

export default function ProjectOidcClient() {
  const { project } = useProject();
  const params = useParams();
  const client = useQuery(OidcClientService.method.getOidcClient, {
    name: `${project.name}/oidcClients/${params.client}`,
  });

  return (
    <ResourcePage
      to="../oidc"
      label="OpenID Connect"
      query={client}
      missing={{
        icon: faAddressCard,
        title: "Client not found",
        back: "Back to OpenID Connect",
        text: "No client with this ID exists in this project. It may have been deleted.",
      }}
    >
      {(data) => data.oidcClient && <ClientDetail client={data.oidcClient} />}
    </ResourcePage>
  );
}
