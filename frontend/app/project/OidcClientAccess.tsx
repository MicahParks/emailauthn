import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useProject } from "~/dashboard/context";
import { useEveryGroup } from "~/data/groups";
import { selectedList } from "~/data/params";
import { OidcClientKind, type OidcClient } from "~/gen/emailauthn/admin/v1/oidc_client_pb";
import type { Group } from "~/gen/emailauthn/v1/group_pb";
import { inputChecked } from "~/ui/form";
import { Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";

type Access = Pick<OidcClient, "allowedGroups" | "alwaysReauthenticate" | "introspectionAllowed">;

export function OidcClientAccess({
  client,
  pending,
  onSave,
}: {
  client: OidcClient;
  pending: boolean;
  onSave: (fields: Partial<Access>, path: string) => void;
}) {
  const { project, canDevelop } = useProject();
  const groups = useEveryGroup(project.name);
  const unlisted = (every: Group[]) =>
    client.allowedGroups.filter((name) => !every.some((group) => group.name === name));

  return (
    <Section
      title="Who may sign in"
      description="Rules this client adds to the project's own. Each change is saved as you make it."
    >
      <div className="flex max-w-xl flex-col gap-6">
        <QueryView query={groups} rows={1}>
          {(every) => (
            <wa-select
              label="Allowed groups"
              hint={
                every.length === 0
                  ? "This project has no groups yet, so every user may sign in through this client."
                  : "Leave it empty to admit every user. With groups listed, only their group members get a code or a refreshed token; anyone else is told they have no access."
              }
              placeholder="Every user"
              multiple
              with-clear
              max-options-visible={3}
              disabled={!canDevelop || pending || every.length === 0}
              value={client.allowedGroups}
              onChange={(event) =>
                onSave(
                  { allowedGroups: [...selectedList(event), ...unlisted(every)] },
                  "allowed_groups",
                )
              }
            >
              {every.map((group) => (
                <wa-option key={group.name} value={group.name} label={group.displayName}>
                  {group.displayName}
                </wa-option>
              ))}
            </wa-select>
          )}
        </QueryView>
        <wa-switch
          checked={client.alwaysReauthenticate}
          disabled={!canDevelop || pending}
          hint="Off: a user already signed in to one of this project's clients in this browser is sent straight back. On: this client always shows the hosted sign-in page."
          onChange={(event) =>
            onSave({ alwaysReauthenticate: inputChecked(event) }, "always_reauthenticate")
          }
        >
          Always ask the user to sign in
        </wa-switch>
        {client.kind === OidcClientKind.CONFIDENTIAL && (
          <wa-switch
            checked={client.introspectionAllowed}
            disabled={!canDevelop || pending}
            hint="Lets this client ask the introspection endpoint whether a token is still active. Turn it on for an API or gateway that checks tokens it did not request."
            onChange={(event) =>
              onSave({ introspectionAllowed: inputChecked(event) }, "introspection_allowed")
            }
          >
            May introspect tokens
          </wa-switch>
        )}
      </div>
    </Section>
  );
}
