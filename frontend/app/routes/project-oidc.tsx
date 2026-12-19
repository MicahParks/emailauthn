import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useQuery } from "@connectrpc/connect-query";
import { faAddressCard } from "@fortawesome/sharp-regular-svg-icons/faAddressCard";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { lastSegment } from "~/api/names";
import { useProject } from "~/dashboard/context";
import { plural } from "~/data/format";
import { OidcClientService } from "~/gen/emailauthn/admin/v1/oidc_client_service_pb";
import { holdFirstSecret } from "~/project/OidcClientSecrets";
import { ClientKind } from "~/ui/ClientKind";
import { Code } from "~/ui/Code";
import { CopyValue } from "~/ui/CopyValue";
import { OidcClientDialog } from "~/ui/OidcClientDialog";
import { Definition, EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { PAGE_DOCS } from "~/site";

const DISCOVERY_PATH = "/.well-known/openid-configuration";

const endpoints: [term: string, path: string, label: string][] = [
  ["Issuer", "", "issuer"],
  ["Authorization endpoint", "/authorize", "authorization endpoint"],
  ["Token endpoint", "/token", "token endpoint"],
  ["Userinfo endpoint", "/userinfo", "userinfo endpoint"],
  ["JWKS", "/.well-known/jwks.json", "JWKS URL"],
];

const scopes: [name: string, meaning: string][] = [
  ["openid", "Required on every request."],
  ["email", "Adds the email and email_verified claims to the ID token."],
  ["offline_access", "Adds a refresh token to the token response."],
];

export default function ProjectOidc() {
  const { project, canDevelop } = useProject();
  const navigate = useNavigate();
  const [creating, setCreating] = useState(false);

  const clients = useQuery(OidcClientService.method.listOidcClients, { parent: project.name });

  const newButton = canDevelop && (
    <wa-button variant="brand" onClick={() => setCreating(true)}>
      <FontAwesomeIcon slot="start" icon={faPlus} />
      New client
    </wa-button>
  );

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.oidc}
        title="OpenID Connect"
        description="Plug EmailAuthn into anything that accepts a generic OpenID Connect provider, with no SDK. Register the application as a client here, then give it the discovery URL. Open a client for its secrets, who may sign in through it, and its logo."
        actions={newButton}
      />

      <Section
        title="Provider"
        description="What an application needs to know about this project. Most ask only for the discovery URL and find the rest there."
      >
        <QueryView query={clients} rows={4}>
          {(data) => {
            const issuer = data.discoveryUri.endsWith(DISCOVERY_PATH)
              ? data.discoveryUri.slice(0, -DISCOVERY_PATH.length)
              : "";
            return (
              <dl className="divide-y divide-line">
                <Definition term="Discovery URL">
                  <CopyValue value={data.discoveryUri} label="discovery URL" wrap />
                </Definition>
                {issuer !== "" &&
                  endpoints.map(([term, path, label]) => (
                    <Definition key={term} term={term}>
                      <CopyValue value={issuer + path} label={label} wrap />
                    </Definition>
                  ))}
                <Definition term="Scopes">
                  <ul className="flex flex-col gap-1.5">
                    {scopes.map(([name, meaning]) => (
                      <li key={name} className="flex flex-wrap items-baseline gap-x-3">
                        <Code>{name}</Code>
                        <span className="text-quiet">{meaning}</span>
                      </li>
                    ))}
                  </ul>
                </Definition>
              </dl>
            );
          }}
        </QueryView>
      </Section>

      <Section title="Clients" flush>
        <QueryView query={clients}>
          {(data) =>
            data.oidcClients.length === 0 ? (
              <EmptyState icon={faAddressCard} title="No clients yet" action={newButton}>
                Register each application that signs users in through this project.
              </EmptyState>
            ) : (
              <Table label="OpenID Connect clients">
                <thead>
                  <tr>
                    <Th>Client</Th>
                    <Th>Redirect URIs</Th>
                    <Th>Who may sign in</Th>
                    <Th>Created</Th>
                  </tr>
                </thead>
                <tbody>
                  {data.oidcClients.map((client) => (
                    <Row key={client.name}>
                      <Td>
                        <div className="mb-1.5 flex flex-wrap items-center gap-2">
                          <Link
                            to={lastSegment(client.name)}
                            className="font-medium text-brand-text hover:underline"
                          >
                            {client.displayName}
                          </Link>
                          <ClientKind kind={client.kind} />
                        </div>
                        <div className="w-max">
                          <CopyValue value={client.clientId} label="client ID" />
                        </div>
                      </Td>
                      <Td className="tabular-nums">
                        {client.redirectUris.length === 0 ? (
                          <span className="text-warning-text">None</span>
                        ) : (
                          client.redirectUris.length
                        )}
                      </Td>
                      <Td>
                        {client.allowedGroups.length === 0
                          ? "Every user"
                          : `Users in ${plural(client.allowedGroups.length, "group")}`}
                      </Td>
                      <Td>
                        <Time value={client.createTime} />
                      </Td>
                    </Row>
                  ))}
                </tbody>
              </Table>
            )
          }
        </QueryView>
      </Section>

      <OidcClientDialog
        open={creating}
        client={null}
        parent={project.name}
        onClose={() => setCreating(false)}
        onCreated={(client, secret) => {
          if (secret) holdFirstSecret(client, secret.secret);
          void navigate(lastSegment(client.name));
        }}
      />
    </>
  );
}
