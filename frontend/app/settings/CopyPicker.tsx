import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import type { EmailPurpose, TemplateCopy } from "~/gen/emailauthn/admin/v1/branding_pb";
import type { SecurityNoticeKind } from "~/gen/emailauthn/dashboard/v1/branding_pb";
import { emailPurposeLabel } from "~/ui/EmailStatus";
import { inputValue } from "~/ui/form";
import { isNotice, localeLabel, notices, purposes, type DesignView } from "./copy";

const FIELD = "min-w-0 flex-1 basis-76";

export function CopyPicker({
  view,
  locales,
  copies,
  onView,
}: {
  view: DesignView;
  locales: string[];
  copies: TemplateCopy[];
  onView: (patch: Partial<DesignView>) => void;
}) {
  return (
    <div className="flex flex-wrap gap-3">
      <wa-select
        label="Email"
        className={FIELD}
        value={String(view.purpose)}
        onChange={(event) => onView({ purpose: Number(inputValue(event)) as EmailPurpose })}
      >
        {purposes.map((purpose) => (
          <wa-option key={purpose} value={String(purpose)} label={emailPurposeLabel(purpose)}>
            {emailPurposeLabel(purpose)}
            {copies.find((copy) => copy.purpose === purpose)?.customized && (
              <wa-badge slot="end" variant="brand" appearance="filled-outlined">
                Customized
              </wa-badge>
            )}
          </wa-option>
        ))}
      </wa-select>
      <wa-select
        label="Language"
        className={FIELD}
        value={view.locale}
        onChange={(event) => onView({ locale: inputValue(event) })}
      >
        {locales.map((locale) => (
          <wa-option key={locale} value={locale}>
            {localeLabel(locale)}
          </wa-option>
        ))}
      </wa-select>
      {isNotice(view) && (
        <wa-select
          label="Notice"
          className="basis-full"
          value={String(view.notice)}
          onChange={(event) => onView({ notice: Number(inputValue(event)) as SecurityNoticeKind })}
        >
          {notices.map((notice) => (
            <wa-option key={notice.kind} value={String(notice.kind)}>
              {notice.label}
            </wa-option>
          ))}
        </wa-select>
      )}
    </div>
  );
}
