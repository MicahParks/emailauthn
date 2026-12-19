import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/color-picker/color-picker.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/textarea/textarea.js";
import { useMutation } from "@connectrpc/connect-query";
import type { FormEvent } from "react";
import { Link } from "react-router";
import { useProject, useRefresh } from "~/dashboard/context";
import type { Branding } from "~/gen/emailauthn/admin/v1/branding_pb";
import { BrandingService } from "~/gen/emailauthn/admin/v1/branding_service_pb";
import { Code } from "~/ui/Code";
import { Failure, isStale } from "~/ui/Failure";
import { inputValue } from "~/ui/form";
import { Section } from "~/ui/Page";
import { toast } from "~/ui/toast";
import type { Draft } from "./draft";

export type BrandingFields = Pick<
  Branding,
  | "productName"
  | "brandColor"
  | "logoLinkUri"
  | "footerText"
  | "termsUri"
  | "privacyUri"
  | "supportUri"
>;

const links = [
  { key: "termsUri", label: "Terms of service", placeholder: "https://example.com/terms" },
  { key: "privacyUri", label: "Privacy policy", placeholder: "https://example.com/privacy" },
  {
    key: "supportUri",
    label: "Support",
    placeholder: "https://example.com/support",
    hint: "A security notice email also sends a user who does not recognize a change here.",
  },
] as const;

export function BrandingForm({
  branding,
  draft,
}: {
  branding: Branding;
  draft: Draft<BrandingFields>;
}) {
  const { isAdmin } = useProject();
  const refresh = useRefresh();
  const form = draft.value;
  const update = useMutation(BrandingService.method.updateBranding, {
    onMutate: () => form,
    onSuccess: async (response, request, sent) => {
      draft.follow(request.branding?.etag ?? "", response.branding?.etag ?? "");
      await refresh();
      draft.settle(sent);
      toast.success("Branding saved.");
    },
  });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (update.isPending) return;
    update.mutate({
      branding: { name: branding.name, etag: draft.etag, ...form },
      updateMask: { paths: draft.paths },
    });
  };
  const discard = () => {
    draft.reset();
    update.reset();
  };

  return (
    <Section
      title="Branding"
      description={
        <>
          How your emails and hosted sign-in page look. The preview follows the form before you
          save. Whether an email carries a code, a link, or both is set under{" "}
          <Link to="../sign-in" className="font-medium text-brand-text underline">
            Sign-in methods
          </Link>
          .
        </>
      }
    >
      <form onSubmit={submit} className="flex flex-col gap-5">
        <wa-input
          label="Product name"
          hint="Replaces {product} in the copy, and stands in for the logo when there is none."
          required
          maxlength={100}
          disabled={!isAdmin}
          value={form.productName}
          onInput={(event) => draft.set({ productName: inputValue(event) })}
        />
        <wa-color-picker
          format="hex"
          withoutFormatToggle
          hint="The button and accents. It sits on a white card, so pick a color that shows there."
          disabled={!isAdmin}
          value={form.brandColor}
          onInput={(event) => draft.set({ brandColor: inputValue(event) })}
        >
          <span slot="label">
            Brand color
            <Code className="ml-2 font-normal text-quiet">{form.brandColor}</Code>
          </span>
        </wa-color-picker>
        <wa-input
          label="Logo link"
          type="url"
          placeholder="https://example.com"
          hint="Where the logo goes when clicked. An https URL, or empty for no link."
          disabled={!isAdmin}
          value={form.logoLinkUri}
          onInput={(event) => draft.set({ logoLinkUri: inputValue(event) })}
        />
        <wa-textarea
          label="Footer text"
          rows={2}
          maxlength={300}
          hint="A line beneath the card, such as your company name and postal address."
          disabled={!isAdmin}
          value={form.footerText}
          onInput={(event) => draft.set({ footerText: inputValue(event) })}
        />
        <div className="flex flex-col gap-5 pt-5 line-t">
          <div>
            <h3 className="font-medium">Links</h3>
            <p className="max-w-2xl text-sm text-quiet">
              Shown beneath the sign-in form, on the hosted sign-in page and in the drop-in
              components. Each is an https URL, or empty for none.
            </p>
          </div>
          {links.map((link) => (
            <wa-input
              key={link.key}
              label={link.label}
              type="url"
              placeholder={link.placeholder}
              hint={"hint" in link ? link.hint : undefined}
              disabled={!isAdmin}
              value={form[link.key]}
              onInput={(event) => draft.set({ [link.key]: inputValue(event) })}
            />
          ))}
        </div>
        <Failure error={update.error} what="This branding" onReloaded={discard} />
        {isAdmin && (
          <div className="flex flex-wrap gap-2">
            <wa-button
              type="submit"
              variant="brand"
              disabled={!draft.dirty || isStale(update.error)}
              loading={update.isPending}
            >
              Save branding
            </wa-button>
            {draft.dirty && (
              <wa-button appearance="outlined" onClick={discard}>
                Discard
              </wa-button>
            )}
          </div>
        )}
      </form>
    </Section>
  );
}
