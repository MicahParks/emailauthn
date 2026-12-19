import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/textarea/textarea.js";
import { useMutation } from "@connectrpc/connect-query";
import { useState, type FormEvent } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import type { TemplateCopy } from "~/gen/emailauthn/admin/v1/branding_pb";
import { BrandingService } from "~/gen/emailauthn/admin/v1/branding_service_pb";
import type { SecurityNoticeCopy } from "~/gen/emailauthn/dashboard/v1/branding_pb";
import { Confirm } from "~/ui/Confirm";
import { emailPurposeLabel } from "~/ui/EmailStatus";
import { inputValue } from "~/ui/form";
import { Section } from "~/ui/Page";
import { Loading } from "~/ui/Query";
import { toast } from "~/ui/toast";
import {
  copyFields,
  draftCopy,
  fixedPreset,
  isNotice,
  localeLabel,
  type CopyEdit,
  type CopyStrings,
  type DesignView,
} from "./copy";
import { CopyPicker } from "./CopyPicker";
import { editsAfter } from "./draft";
import { Failure } from "~/ui/Failure";

function CopyForm({
  copy,
  builtIn,
  edits,
  locked,
  onEdit,
}: {
  copy: TemplateCopy;
  builtIn: TemplateCopy | undefined;
  edits: Partial<CopyStrings> | undefined;
  locked: boolean;
  onEdit: (edit: CopyEdit) => void;
}) {
  const refresh = useRefresh();
  const [restoring, setRestoring] = useState(false);
  const { strings, dirty } = draftCopy(copy, builtIn, edits);
  const fields = copyFields.filter((field) => builtIn?.[field.key] !== "");
  const fixed = fixedPreset(copy.purpose);
  const what = `${emailPurposeLabel(copy.purpose).toLowerCase()} email in ${localeLabel(copy.locale)}`;

  const update = useMutation(BrandingService.method.updateTemplateCopy, {
    onMutate: () => strings,
    onSuccess: async (_response, _request, sent) => {
      await refresh();
      onEdit((current) => editsAfter(current, sent));
      toast.success("Copy saved.");
    },
  });
  const restore = useMutation(BrandingService.method.deleteTemplateCopy, {
    onSuccess: async () => {
      await refresh();
      onEdit(() => ({}));
      setRestoring(false);
      toast.success("The built-in text is back.");
    },
    onError: (error) => toast.error(error),
  });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (update.isPending) return;
    update.mutate({ templateCopy: { name: copy.name, ...strings } });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <wa-badge variant={copy.customized ? "brand" : "neutral"} appearance="filled-outlined">
          {copy.customized ? "Customized" : "Built-in text"}
        </wa-badge>
        {(!locked || fixed) && (
          <span className="text-quiet">
            {!locked &&
              "A field shows the built-in text until you type your own. Clear it and save to go back. "}
            {fixed && `This email is ${fixed.always}, so the fields it never shows are left out.`}
          </span>
        )}
      </div>
      {fields.map((field) => {
        const shared = {
          label: field.label,
          hint: field.note,
          placeholder: builtIn?.[field.key] ?? "",
          disabled: locked,
          value: strings[field.key],
          onInput: (event: Event) => {
            const text = inputValue(event);
            onEdit((current) => ({ ...current, [field.key]: text }));
          },
        };
        return "long" in field ? (
          <wa-textarea key={field.key} rows={2} resize="auto" maxlength={600} {...shared} />
        ) : (
          <wa-input key={field.key} maxlength={field.key === "subject" ? 150 : 600} {...shared} />
        );
      })}
      <Failure error={update.error} />
      {!locked && (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap gap-2">
            <wa-button
              type="submit"
              appearance="outlined"
              disabled={!dirty}
              loading={update.isPending}
            >
              Save copy
            </wa-button>
            {dirty && (
              <wa-button
                appearance="plain"
                onClick={() => {
                  onEdit(() => ({}));
                  update.reset();
                }}
              >
                Discard
              </wa-button>
            )}
          </div>
          {copy.customized && (
            <wa-button variant="danger" appearance="outlined" onClick={() => setRestoring(true)}>
              Restore defaults
            </wa-button>
          )}
        </div>
      )}
      <Confirm
        open={restoring}
        title="Restore the built-in text?"
        confirmLabel="Restore defaults"
        danger
        pending={restore.isPending}
        onConfirm={() => restore.mutate({ name: copy.name })}
        onClose={() => setRestoring(false)}
      >
        Your text for the {what} is deleted, and the email goes back to the built-in text. Other
        emails and languages keep theirs.
      </Confirm>
    </form>
  );
}

const noticeFills = [
  { placeholder: "{email}", note: "{email} is the address, masked." },
  { placeholder: "{provider}", note: "{provider} is the social provider's name." },
];

function NoticeCopy({ copy }: { copy: SecurityNoticeCopy }) {
  const text = copy.subject + copy.heading + copy.body;
  const fills = noticeFills
    .filter((fill) => text.includes(fill.placeholder))
    .map((fill) => ` ${fill.note}`)
    .join("");
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <wa-badge variant="neutral" appearance="filled-outlined">
          Built-in text
        </wa-badge>
        <span className="text-quiet">
          A security notice's text can't be customized, so it always says plainly what changed. It
          carries your branding.
          {fills}
        </span>
      </div>
      <wa-input label="Subject" readonly value={copy.subject} />
      <wa-input label="Heading" readonly value={copy.heading} />
      <wa-textarea label="Body" rows={2} resize="auto" readonly value={copy.body} />
    </div>
  );
}

export function CopyEditor({
  view,
  locales,
  copies,
  defaults,
  notice,
  edits,
  onView,
  onEdit,
}: {
  view: DesignView;
  locales: string[];
  copies: TemplateCopy[];
  defaults: TemplateCopy[];
  notice: SecurityNoticeCopy | undefined;
  edits: Partial<CopyStrings> | undefined;
  onView: (patch: Partial<DesignView>) => void;
  onEdit: (name: string, edit: CopyEdit) => void;
}) {
  const { isAdmin } = useProject();
  const copy = copies.find((candidate) => candidate.purpose === view.purpose);
  return (
    <Section
      title="Copy"
      description="The words in each email, per language. Your text may use {product} for the product name and {minutes} for the lifetime; {code} works in the subject only."
    >
      <div className="flex flex-col gap-5">
        <CopyPicker view={view} locales={locales} copies={copies} onView={onView} />
        {isNotice(view) ? (
          notice ? (
            <NoticeCopy copy={notice} />
          ) : (
            <Loading rows={3} />
          )
        ) : copy ? (
          <CopyForm
            key={copy.name}
            copy={copy}
            builtIn={defaults.find((candidate) => candidate.purpose === copy.purpose)}
            edits={edits}
            locked={!isAdmin}
            onEdit={(edit) => onEdit(copy.name, edit)}
          />
        ) : (
          <Loading rows={6} />
        )}
      </div>
    </Section>
  );
}
