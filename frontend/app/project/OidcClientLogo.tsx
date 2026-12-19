import { useMutation } from "@connectrpc/connect-query";
import { useState } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import type { OidcClient } from "~/gen/emailauthn/admin/v1/oidc_client_pb";
import { OidcClientService } from "~/gen/emailauthn/admin/v1/oidc_client_service_pb";
import { Confirm } from "~/ui/Confirm";
import { isStale, useChangedElsewhere } from "~/ui/Failure";
import { kilobytes, LogoField } from "~/ui/LogoField";
import { Section } from "~/ui/Page";
import { toast } from "~/ui/toast";

const LOGO_MAX_BYTES = 512 * 1024;

export function OidcClientLogo({ client }: { client: OidcClient }) {
  const { canDevelop } = useProject();
  const refresh = useRefresh();
  const [removing, setRemoving] = useState(false);
  const changed = useChangedElsewhere("This client", "");
  const upload = useMutation(OidcClientService.method.uploadOidcClientLogo, {
    onSuccess: async () => {
      await refresh();
      toast.success("Logo saved.");
    },
    onError: (error) => {
      if (isStale(error)) changed.onError(error);
    },
  });
  const remove = useMutation(OidcClientService.method.deleteOidcClientLogo, {
    onSuccess: async () => {
      await refresh();
      setRemoving(false);
      toast.success("Logo removed.");
    },
    onError: (error) => {
      if (isStale(error)) setRemoving(false);
      changed.onError(error);
    },
  });

  return (
    <Section
      title="Logo"
      description={`The hosted sign-in page shows it above “Sign in to ${client.displayName}”, in place of the project's own logo. A PNG or JPEG of at most ${kilobytes(LOGO_MAX_BYTES)} KB.`}
    >
      <div className="flex max-w-md flex-col gap-3">
        {changed.notice}
        <LogoField
          uri={client.logoUri}
          alt={`${client.displayName} logo`}
          empty={<span className="text-sm text-quiet">No logo</span>}
          swatch="bg-surface"
          accept="image/png,image/jpeg"
          own={client.logoUri !== ""}
          editable={canDevelop}
          maxBytes={LOGO_MAX_BYTES}
          tooBig={(size, most) => `This file is ${size} KB. A logo is at most ${most} KB.`}
          uploading={upload.isPending}
          error={isStale(upload.error) ? null : upload.error}
          onUpload={(content, contentType) =>
            upload.mutate({ name: client.name, content, contentType, etag: client.etag })
          }
          onRemove={() => setRemoving(true)}
        />
      </div>
      <Confirm
        open={removing}
        title="Remove the logo?"
        confirmLabel="Remove logo"
        danger
        pending={remove.isPending}
        onConfirm={() => remove.mutate({ name: client.name, etag: client.etag })}
        onClose={() => setRemoving(false)}
      >
        The hosted sign-in page goes back to the project&rsquo;s own logo for this client.
      </Confirm>
    </Section>
  );
}
