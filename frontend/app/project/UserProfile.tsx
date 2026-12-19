import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useMutation } from "@connectrpc/connect-query";
import type { FormEvent } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import { ProjectUserService } from "~/gen/emailauthn/admin/v1/user_service_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { useDraft } from "~/settings/draft";
import { Failure } from "~/ui/Failure";
import { inputValue } from "~/ui/form";
import { JsonField, jsonText, parseJsonObject } from "~/ui/JsonField";
import { Section } from "~/ui/Page";
import { toast } from "~/ui/toast";

const METADATA_LIMIT = 8 * 1024;

const CLAIMS_LIMIT = 2 * 1024;

export function UserProfile({ user }: { user: User }) {
  const { canDevelop } = useProject();
  const refresh = useRefresh();
  const draft = useDraft({
    displayName: user.displayName,
    externalId: user.externalId,
    metadata: jsonText(user.metadata),
    customClaims: jsonText(user.customClaims),
  });
  const form = draft.value;

  const save = useMutation(ProjectUserService.method.updateProjectUser, {
    onMutate: () => form,
    onSuccess: async (_response, _request, sent) => {
      await refresh();
      draft.settle(sent);
      toast.success("User saved. New claims appear in the next access token.");
    },
  });

  const parsedMetadata = parseJsonObject(form.metadata, METADATA_LIMIT);
  const parsedClaims = parseJsonObject(form.customClaims, CLAIMS_LIMIT);
  const invalid = parsedMetadata.error !== undefined || parsedClaims.error !== undefined;

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (invalid || !draft.dirty || save.isPending) return;
    save.mutate({
      user: {
        name: user.name,
        displayName: form.displayName.trim(),
        externalId: form.externalId.trim(),
        metadata: parsedMetadata.value,
        customClaims: parsedClaims.value,
      },
      updateMask: { paths: draft.paths },
    });
  };

  return (
    <Section
      title="Profile and app data"
      description="Their name, and your own identifier and data for this user."
    >
      <form onSubmit={submit} className="flex max-w-2xl flex-col gap-5">
        <wa-input
          label="Display name"
          hint="Their name: the name claim an OpenID Connect client receives with the profile scope. Leave it empty for none."
          maxlength={200}
          autocomplete="off"
          readonly={!canDevelop}
          value={form.displayName}
          onInput={(event) => draft.set({ displayName: inputValue(event) })}
        />
        <wa-input
          label="External ID"
          hint="Your own identifier for this user, unique within the project. Leave it empty for none."
          maxlength={255}
          autocomplete="off"
          readonly={!canDevelop}
          value={form.externalId}
          onInput={(event) => draft.set({ externalId: inputValue(event) })}
        />
        <JsonField
          label="Metadata"
          hint="A JSON object returned to your backend only, never to a browser or a token. At most 8 KiB."
          value={form.metadata}
          readonly={!canDevelop}
          error={parsedMetadata.error}
          onChange={(metadata) => draft.set({ metadata })}
        />
        <JsonField
          label="Custom claims"
          hint="A JSON object copied into every access token under claims. At most 2 KiB."
          value={form.customClaims}
          readonly={!canDevelop}
          error={parsedClaims.error}
          onChange={(customClaims) => draft.set({ customClaims })}
        />
        <Failure error={save.error} />
        {canDevelop && (
          <div className="flex flex-wrap items-center gap-3">
            <wa-button
              type="submit"
              variant="brand"
              loading={save.isPending}
              disabled={invalid || !draft.dirty}
            >
              Save changes
            </wa-button>
            {draft.dirty && <span className="text-sm text-quiet">Unsaved changes</span>}
          </div>
        )}
      </form>
    </Section>
  );
}
