import { useMutation } from "@connectrpc/connect-query";
import { useState } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import {
  LogoVariant,
  type Branding,
  type LogoRequirements,
} from "~/gen/emailauthn/admin/v1/branding_pb";
import { BrandingService } from "~/gen/emailauthn/admin/v1/branding_service_pb";
import { Confirm } from "~/ui/Confirm";
import { isStale, useChangedElsewhere } from "~/ui/Failure";
import { kilobytes, LogoField } from "~/ui/LogoField";
import { Section } from "~/ui/Page";
import { toast } from "~/ui/toast";
import type { FollowEtag } from "./draft";

function LogoSlot({
  branding,
  variant,
  title,
  note,
  swatch,
  uri,
  borrowed = "",
  removal,
  maxBytes,
  onMoved,
}: {
  branding: Branding;
  variant: LogoVariant;
  title: string;
  note: string;
  swatch: string;
  uri: string;
  borrowed?: string;
  removal: string;
  maxBytes: bigint;
  onMoved: FollowEtag;
}) {
  const { isAdmin } = useProject();
  const refresh = useRefresh();
  const [removing, setRemoving] = useState(false);
  const own = uri !== "" && borrowed === "";
  const { name, etag } = branding;
  const icon = variant === LogoVariant.ICON;
  const noun = icon ? "icon" : "logo";
  const changed = useChangedElsewhere("This branding", "");

  const upload = useMutation(BrandingService.method.uploadLogo, {
    onMutate: () => etag,
    onSuccess: async (response, _, before) => {
      onMoved(before, response.branding?.etag ?? "");
      await refresh();
      toast.success(`${title} saved.`);
    },
    onError: (error) => {
      if (isStale(error)) changed.onError(error);
    },
  });
  const remove = useMutation(BrandingService.method.deleteLogo, {
    onMutate: () => etag,
    onSuccess: async (response, _, before) => {
      onMoved(before, response.branding?.etag ?? "");
      await refresh();
      setRemoving(false);
      toast.success(`${title} removed.`);
    },
    onError: (error) => {
      if (isStale(error)) setRemoving(false);
      changed.onError(error);
    },
  });
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <div>
        <h3 className="font-medium">{title}</h3>
        <p className="text-sm text-quiet">{note}</p>
      </div>
      {changed.notice}
      <LogoField
        uri={uri}
        alt={title}
        empty={<span className="text-sm opacity-70">No {noun}</span>}
        swatch={swatch}
        accept={icon ? "image/png" : "image/*"}
        own={own}
        editable={isAdmin}
        maxBytes={maxBytes}
        tooBig={(size, most) => `This file is ${size} KB. The most is ${most} KB.`}
        uploading={upload.isPending}
        error={isStale(upload.error) ? null : upload.error}
        onUpload={(content, contentType) =>
          upload.mutate({ name, variant, content, contentType, etag })
        }
        onRemove={() => setRemoving(true)}
      >
        {borrowed && <p className="text-sm text-quiet">{borrowed}</p>}
      </LogoField>
      <Confirm
        open={removing}
        title={`Remove the ${title.toLowerCase()}?`}
        confirmLabel={`Remove ${noun}`}
        danger
        pending={remove.isPending}
        onConfirm={() => remove.mutate({ name, variant, etag })}
        onClose={() => setRemoving(false)}
      >
        {removal}
      </Confirm>
    </div>
  );
}

export function LogoSlots({
  branding,
  requirements,
  onMoved,
}: {
  branding: Branding;
  requirements: LogoRequirements;
  onMoved: FollowEtag;
}) {
  const types = requirements.contentTypes
    .map((type) => type.replace("image/", "").toUpperCase())
    .join(" or ");
  const light = branding.logoUri !== "" && branding.logoUri !== branding.logoDarkUri;
  const dark = branding.logoDarkUri !== "";
  return (
    <Section
      title="Logos"
      description={`${types}, at most ${kilobytes(requirements.maxBytes)} KB. Email clients do not show SVG or WebP.`}
    >
      <div className="flex flex-col gap-5">
        <p className="max-w-2xl text-sm">
          A logo is shown at up to {requirements.displayMaxWidth}×{requirements.displayMaxHeight}{" "}
          px. Upload it at {requirements.recommendedWidth}×{requirements.recommendedHeight} px so it
          stays sharp on high-density screens. A wide PNG with a transparent background works best.
        </p>
        <div className="grid gap-6 sm:grid-cols-2">
          <LogoSlot
            branding={branding}
            variant={LogoVariant.LIGHT}
            title="Light logo"
            note="For light mode."
            swatch="bg-white text-ink"
            uri={branding.logoUri}
            borrowed={!light && dark ? "Using the dark logo until you upload a light one." : ""}
            removal="Light-mode emails show the dark logo if there is one, or the product name."
            maxBytes={requirements.maxBytes}
            onMoved={onMoved}
          />
          <LogoSlot
            branding={branding}
            variant={LogoVariant.DARK}
            title="Dark logo"
            note="For dark mode. Optional."
            swatch="bg-ink text-paper"
            uri={branding.logoDarkUri || branding.logoUri}
            borrowed={light && !dark ? "Using the light logo. Check that it reads on dark." : ""}
            removal="Dark-mode emails go back to the light logo."
            maxBytes={requirements.maxBytes}
            onMoved={onMoved}
          />
          <LogoSlot
            branding={branding}
            variant={LogoVariant.ICON}
            title="Icon"
            note="A square PNG of 32 to 512 px. No email shows it: your own pages read it from GetProjectConfig, for a favicon or an app icon."
            swatch="bg-white text-ink"
            uri={branding.iconUri}
            removal="GetProjectConfig stops reporting an icon, so a page that shows it has none."
            maxBytes={requirements.maxBytes}
            onMoved={onMoved}
          />
        </div>
      </div>
    </Section>
  );
}
