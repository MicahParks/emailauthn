import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/spinner/spinner.js";
import { useQuery } from "@connectrpc/connect-query";
import { useEffect, useState } from "react";
import { errorMessage } from "~/api/transport";
import type { Branding, TemplateCopy } from "~/gen/emailauthn/admin/v1/branding_pb";
import { EmailTheme } from "~/gen/emailauthn/dashboard/v1/branding_pb";
import {
  PreviewService,
  type PreviewEmailResponse,
} from "~/gen/emailauthn/dashboard/v1/preview_service_pb";
import type { EmailPreset } from "~/gen/emailauthn/v1/email_pb";
import { Section } from "~/ui/Page";
import { PreviewFrame } from "~/ui/PreviewFrame";
import { Loading } from "~/ui/Query";
import { Segmented } from "~/ui/Segmented";
import { fixedPreset, isNotice, presets, type CopyStrings, type DesignView } from "./copy";
import { CopyPicker } from "./CopyPicker";
import { useDebounced } from "./draft";

type Drafts = {
  branding: Pick<
    Branding,
    "productName" | "brandColor" | "logoLinkUri" | "footerText" | "supportUri"
  >;
  templateCopy?: CopyStrings;
};

const widths = { desktop: { width: 600, height: 640 }, phone: { width: 375, height: 560 } };

export function EmailPreview({
  name,
  view,
  locales,
  copies,
  drafts,
  onView,
}: {
  name: string;
  view: DesignView;
  locales: string[];
  copies: TemplateCopy[];
  drafts: Drafts;
  onView: (patch: Partial<DesignView>) => void;
}) {
  const [theme, setTheme] = useState<"light" | "dark">("light");
  const [device, setDevice] = useState<keyof typeof widths>("desktop");
  const [shown, setShown] = useState<PreviewEmailResponse>();
  const settled = useDebounced(JSON.stringify(drafts), 400);
  const notice = isNotice(view);
  const fixed = fixedPreset(view.purpose);
  const preset = fixed?.value ?? view.preset;
  const preview = useQuery(PreviewService.method.previewEmail, {
    name,
    preset,
    purpose: view.purpose,
    securityNoticeKind: view.notice,
    locale: view.locale,
    theme: theme === "dark" ? EmailTheme.DARK : EmailTheme.LIGHT,
    ...(JSON.parse(settled) as Drafts),
  });
  useEffect(() => {
    if (preview.data) setShown(preview.data);
  }, [preview.data]);

  return (
    <Section
      title="Preview"
      description={`What the server would send, with ${notice ? "a sample device and IP address" : "a sample code and link"}, from the form as it stands, saved or not.`}
      actions={preview.isFetching && <wa-spinner />}
    >
      <div className="flex flex-col gap-4">
        <CopyPicker view={view} locales={locales} copies={copies} onView={onView} />
        <div className="flex flex-wrap gap-x-5 gap-y-3">
          {!notice && (
            <Segmented
              label="Preset"
              value={String(preset)}
              choices={presets.map((choice) => [String(choice.value), choice.short])}
              size="s"
              hint={fixed && `This email is ${fixed.always}.`}
              disabled={fixed !== undefined}
              onChange={(chosen) => onView({ preset: Number(chosen) as EmailPreset })}
            />
          )}
          <Segmented
            label="Theme"
            value={theme}
            choices={[
              ["light", "Light"],
              ["dark", "Dark"],
            ]}
            size="s"
            onChange={setTheme}
          />
          <Segmented
            label="Width"
            value={device}
            choices={[
              ["desktop", "Desktop"],
              ["phone", "Phone"],
            ]}
            size="s"
            onChange={setDevice}
          />
        </div>
        {preview.error && (
          <wa-callout variant="danger" size="s">
            {errorMessage(preview.error)}
          </wa-callout>
        )}
        {shown ? (
          <>
            <p className="text-sm">
              <span className="text-quiet">Subject</span>{" "}
              <span className="font-medium">{shown.subject}</span>
            </p>
            <PreviewFrame title="Email preview" html={shown.html} {...widths[device]} />
          </>
        ) : (
          preview.isPending && <Loading rows={5} />
        )}
      </div>
    </Section>
  );
}
