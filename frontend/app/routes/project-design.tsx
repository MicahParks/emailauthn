import { useMutation, useQuery } from "@connectrpc/connect-query";
import { keepPreviousData } from "@tanstack/react-query";
import { useState } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import {
  EmailPurpose,
  type Branding,
  type LogoRequirements,
} from "~/gen/emailauthn/admin/v1/branding_pb";
import { BrandingService } from "~/gen/emailauthn/admin/v1/branding_service_pb";
import { SignInPolicyService } from "~/gen/emailauthn/admin/v1/sign_in_policy_service_pb";
import { SecurityNoticeKind } from "~/gen/emailauthn/dashboard/v1/branding_pb";
import { PreviewService } from "~/gen/emailauthn/dashboard/v1/preview_service_pb";
import { EmailPreset } from "~/gen/emailauthn/v1/email_pb";
import { BrandingForm, type BrandingFields } from "~/settings/BrandingForm";
import { draftCopy, isNotice, type CopyEdits, type DesignView } from "~/settings/copy";
import { CopyEditor } from "~/settings/CopyEditor";
import { useDraft } from "~/settings/draft";
import { EmailPreview } from "~/settings/EmailPreview";
import { LogoSlots } from "~/settings/LogoSlots";
import { AdminNote } from "~/settings/notes";
import { ResetSection } from "~/settings/ResetSection";
import { PageHeader } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { toast } from "~/ui/toast";
import { PAGE_DOCS } from "~/site";

function Design({
  branding,
  requirements,
  preset,
}: {
  branding: Branding;
  requirements: LogoRequirements;
  preset: EmailPreset;
}) {
  const { project, isAdmin } = useProject();
  const refresh = useRefresh();
  const [view, setView] = useState<DesignView>({
    preset,
    purpose: EmailPurpose.SIGN_IN,
    notice: SecurityNoticeKind.PASSWORD_CHANGED,
    locale: "en",
  });
  const [copyEdits, setCopyEdits] = useState<CopyEdits>({});
  const draft = useDraft<BrandingFields>(
    {
      productName: branding.productName,
      brandColor: branding.brandColor,
      logoLinkUri: branding.logoLinkUri,
      footerText: branding.footerText,
      termsUri: branding.termsUri,
      privacyUri: branding.privacyUri,
      supportUri: branding.supportUri,
    },
    branding.etag,
  );
  const reset = useMutation(BrandingService.method.resetBranding, {
    onSuccess: async () => {
      await refresh();
      draft.reset();
      toast.success("Branding reset to its defaults.");
    },
  });
  const listed = useQuery(
    BrandingService.method.listTemplateCopies,
    { parent: project.name, locale: view.locale },
    { placeholderData: keepPreviousData },
  );
  const locales = listed.data?.locales ?? [view.locale];
  const copies = (listed.data?.templateCopies ?? []).filter((copy) => copy.locale === view.locale);
  const copy = copies.find((candidate) => candidate.purpose === view.purpose);
  const defaults = (listed.data?.defaultCopies ?? []).filter((d) => d.locale === view.locale);
  const builtIn = defaults.find((candidate) => candidate.purpose === view.purpose);
  const drafted = copy && draftCopy(copy, builtIn, copyEdits[copy.name]);
  const notices = useQuery(
    PreviewService.method.listSecurityNoticeCopies,
    { parent: project.name, locale: view.locale },
    { enabled: isNotice(view) },
  );
  const { productName, brandColor, logoLinkUri, footerText, supportUri } = draft.value;
  const onView = (patch: Partial<DesignView>) => setView((current) => ({ ...current, ...patch }));

  return (
    <div className="grid gap-x-6 xl:grid-cols-2 xl:items-start">
      <div className="min-w-0">
        <BrandingForm branding={branding} draft={draft} />
        <LogoSlots branding={branding} requirements={requirements} onMoved={draft.follow} />
        <CopyEditor
          view={view}
          locales={locales}
          copies={copies}
          defaults={defaults}
          notice={notices.data?.securityNoticeCopies.find(
            (candidate) => candidate.kind === view.notice,
          )}
          edits={copy && copyEdits[copy.name]}
          onView={onView}
          onEdit={(name, edit) =>
            setCopyEdits((current) => ({ ...current, [name]: edit(current[name] ?? {}) }))
          }
        />
      </div>
      <div className="min-w-0 xl:sticky xl:top-20">
        <EmailPreview
          name={branding.name}
          view={view}
          locales={locales}
          copies={copies}
          drafts={{
            branding: { productName, brandColor, logoLinkUri, footerText, supportUri },
            templateCopy: drafted?.dirty ? drafted.strings : undefined,
          }}
          onView={onView}
        />
      </div>
      {isAdmin && (
        <div className="min-w-0">
          <ResetSection
            what="This branding"
            title="Reset branding"
            description="Puts the branding back to its defaults and deletes every logo. Your copy stays."
            confirmTitle="Reset the branding?"
            pending={reset.isPending}
            onReset={(handlers) =>
              reset.mutate({ name: branding.name, etag: branding.etag }, handlers)
            }
          >
            The product name goes back to{" "}
            <strong className="font-medium">{project.displayName}</strong>, the brand color goes
            back to its default, and the logo link, the footer text, and the three links are
            cleared. The light logo, the dark logo, and the icon are deleted. The copy of each email
            stays as it is.
            {draft.dirty && " Your unsaved branding is discarded."}
          </ResetSection>
        </div>
      )}
    </div>
  );
}

export default function ProjectDesign() {
  const { project } = useProject();
  const branding = useQuery(BrandingService.method.getBranding, {
    name: `${project.name}/branding`,
  });
  const policy = useQuery(SignInPolicyService.method.getSignInPolicy, {
    name: `${project.name}/signInPolicy`,
  });
  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.design}
        title="Email design"
        description="The look and the words of this project's emails. The preview shows every change before you save it."
      />
      <AdminNote />
      <QueryView query={branding}>
        {({ branding: saved, logoRequirements }) =>
          saved &&
          logoRequirements && (
            <QueryView query={policy}>
              {({ signInPolicy }) => (
                <Design
                  branding={saved}
                  requirements={logoRequirements}
                  preset={signInPolicy?.emailPreset || EmailPreset.CODE_AND_LINK}
                />
              )}
            </QueryView>
          )
        }
      </QueryView>
    </>
  );
}
