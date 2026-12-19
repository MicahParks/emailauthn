import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useMutation } from "@connectrpc/connect-query";
import { useState } from "react";
import { useRefresh } from "~/dashboard/context";
import type { ApiKey } from "~/gen/emailauthn/admin/v1/api_key_pb";
import { ApiKeyService } from "~/gen/emailauthn/admin/v1/api_key_service_pb";
import { FormDialog } from "~/ui/FormDialog";
import { Failure } from "~/ui/Failure";
import { inputValue, useSeed } from "~/ui/form";
import { toast } from "~/ui/toast";

export function RenameKey({ apiKey, onClose }: { apiKey: ApiKey | null; onClose: () => void }) {
  const refresh = useRefresh();
  const [name, setName] = useState("");
  const rename = useMutation(ApiKeyService.method.updateApiKey, {
    onSuccess: async () => {
      await refresh();
      onClose();
      toast.success("Key renamed.");
    },
  });
  useSeed(apiKey !== null, apiKey?.name, () => {
    setName(apiKey?.displayName ?? "");
    rename.reset();
  });

  const submit = () => {
    if (!apiKey) return;
    const displayName = name.trim();
    if (displayName === apiKey.displayName) return onClose();
    rename.mutate({
      apiKey: { name: apiKey.name, displayName },
      updateMask: { paths: ["display_name"] },
    });
  };

  return (
    <FormDialog
      label="Rename key"
      open={apiKey !== null}
      submitLabel="Rename"
      pending={rename.isPending}
      onSubmit={submit}
      onClose={onClose}
    >
      <wa-input
        label="Name"
        hint="Only the name changes. The key itself stays the same."
        required
        maxlength={100}
        autocomplete="off"
        value={name}
        onInput={(event) => setName(inputValue(event))}
      />
      <Failure error={rename.error} />
    </FormDialog>
  );
}
