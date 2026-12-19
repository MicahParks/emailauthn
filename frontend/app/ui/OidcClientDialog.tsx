import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import { useRef, useState } from "react";
import {
  OidcClientKind,
  type OidcClient,
  type OidcClientSecret,
} from "~/gen/emailauthn/admin/v1/oidc_client_pb";
import { OidcClientService } from "~/gen/emailauthn/admin/v1/oidc_client_service_pb";
import { Failure } from "./Failure";
import { FormDialog, useResourceSave } from "./FormDialog";
import { inputValue, useSeed } from "./form";
import { ListEditor, type ListDraft } from "./ListEditor";

const UNADDED = "Add this redirect URI, or clear it, then create the client.";

export function OidcClientDialog({
  open,
  client,
  parent,
  onClose,
  onCreated,
}: {
  open: boolean;
  client: OidcClient | null;
  parent: string;
  onClose: () => void;
  onCreated?: (client: OidcClient, secret?: OidcClientSecret) => void;
}) {
  const [displayName, setDisplayName] = useState("");
  const [kind, setKind] = useState(OidcClientKind.CONFIDENTIAL);
  const [redirectUris, setRedirectUris] = useState<string[]>([]);
  const [etag, setEtag] = useState("");
  const redirectUri = useRef<ListDraft>(null);

  const save = useResourceSave(
    OidcClientService.method.createOidcClient,
    OidcClientService.method.updateOidcClient,
    {
      saved: "Client saved.",
      onCreated: (response) => {
        if (response.oidcClient) onCreated?.(response.oidcClient, response.secret);
      },
      onClose,
    },
  );
  const reseed = useSeed(open, client?.name, () => {
    setDisplayName(client?.displayName ?? "");
    setKind(client?.kind ?? OidcClientKind.CONFIDENTIAL);
    setRedirectUris(client?.redirectUris ?? []);
    setEtag(client?.etag ?? "");
    redirectUri.current?.clear();
    save.reset();
  });

  const submit = () => {
    if (redirectUri.current?.refuseTyped(UNADDED)) return;
    if (client) {
      save.update({
        oidcClient: { name: client.name, etag, displayName },
        updateMask: { paths: ["display_name"] },
      });
    } else {
      save.create({ parent, oidcClient: { displayName, kind, redirectUris } });
    }
  };
  const isPublic = kind === OidcClientKind.PUBLIC;

  return (
    <FormDialog
      label={client ? "Rename client" : "New client"}
      open={open}
      submitLabel={client ? "Save" : "Create client"}
      pending={save.pending}
      disabled={save.stale}
      onSubmit={submit}
      onClose={onClose}
      outside={
        <>
          {!client && (
            <div>
              <h3 className="font-medium">Redirect URIs</h3>
              <p className="mt-0.5 mb-3 text-sm text-pretty text-quiet">
                Where the user is sent back with the authorization code. A request must name one of
                these exactly. Use https, or http on localhost
                {isPublic && (
                  <>
                    ; a native app may use a reverse-DNS scheme such as{" "}
                    <code className="font-mono">com.example.app:/callback</code>
                  </>
                )}
                .
              </p>
              <ListEditor
                ref={redirectUri}
                label="Add a redirect URI"
                placeholder="https://app.example.com/callback"
                values={redirectUris}
                emptyText="None yet. The client cannot sign anyone in until it has one."
                onChange={(uris, added) => {
                  setRedirectUris(uris);
                  added?.();
                }}
              />
            </div>
          )}
          <Failure error={save.failure} what="This client" onReloaded={reseed} />
        </>
      }
    >
      <wa-input
        label="Name"
        hint="Users see it on the hosted sign-in page: “Sign in to …”."
        required
        maxlength={100}
        value={displayName}
        onInput={(event) => setDisplayName(inputValue(event))}
      />
      {!client && (
        <wa-radio-group
          label="Kind"
          hint="It cannot be changed later."
          value={String(kind)}
          onChange={(event) => setKind(Number(inputValue(event)))}
        >
          <wa-radio value={String(OidcClientKind.CONFIDENTIAL)}>
            Confidential: a server that can keep a secret
          </wa-radio>
          <wa-radio value={String(OidcClientKind.PUBLIC)}>
            Public: a browser or native app, PKCE only
          </wa-radio>
        </wa-radio-group>
      )}
    </FormDialog>
  );
}
