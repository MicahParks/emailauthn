import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import { useMutation } from "@connectrpc/connect-query";
import { useState } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import { ApiKeyKind, type ApiKey } from "~/gen/emailauthn/admin/v1/api_key_pb";
import { ApiKeyService } from "~/gen/emailauthn/admin/v1/api_key_service_pb";
import { FormDialog } from "~/ui/FormDialog";
import { Failure } from "~/ui/Failure";
import { inputValue } from "~/ui/form";
import { SecretReveal } from "~/ui/SecretReveal";
import { toast } from "~/ui/toast";

export function NewKey({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { project } = useProject();
  const refresh = useRefresh();
  const [name, setName] = useState("");
  const [kind, setKind] = useState<"secret" | "publishable">("secret");
  const [created, setCreated] = useState<ApiKey | null>(null);
  const create = useMutation(ApiKeyService.method.createApiKey, {
    onSuccess: async (response) => {
      await refresh();
      onClose();
      setName("");
      if (response.apiKey?.kind === ApiKeyKind.SECRET) setCreated(response.apiKey);
      else toast.success("Publishable key created.");
    },
  });
  const submit = () => {
    create.mutate({
      parent: project.name,
      apiKey: {
        displayName: name,
        kind: kind === "secret" ? ApiKeyKind.SECRET : ApiKeyKind.PUBLISHABLE,
      },
    });
  };

  return (
    <>
      <FormDialog
        label="New API key"
        open={open}
        submitLabel="Create key"
        pending={create.isPending}
        onSubmit={submit}
        onClose={onClose}
      >
        <wa-input
          label="Name"
          hint="Where it will be used, such as “Production API server”."
          required
          maxlength={100}
          value={name}
          onInput={(event) => setName(inputValue(event))}
        />
        <wa-radio-group
          label="Kind"
          value={kind}
          onChange={(event) => setKind(inputValue(event) as "secret" | "publishable")}
        >
          <wa-radio value="secret">Secret: every method, from your server only</wa-radio>
          <wa-radio value="publishable">
            Publishable: start and finish sign-in from a browser or an app
          </wa-radio>
        </wa-radio-group>
        <Failure error={create.error} />
      </FormDialog>

      <SecretReveal
        open={created !== null}
        title="Your new secret key"
        label="secret key"
        secret={created?.secret ?? ""}
        onClose={() => setCreated(null)}
      >
        <p className="text-sm text-quiet">
          Send it as <code className="font-mono">Authorization: Bearer …</code> from your backend,
          and keep it out of source control.
        </p>
      </SecretReveal>
    </>
  );
}
