import "@awesome.me/webawesome-pro/dist/components/card/card.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faBookOpen } from "@fortawesome/sharp-regular-svg-icons/faBookOpen";
import type { ReactNode } from "react";

export function PageHeader({
  title,
  description,
  actions,
  docs,
}: {
  title: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  docs?: string;
}) {
  return (
    <header className="mb-6 flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
      <div className="min-w-0">
        <h1 className="text-2xl font-semibold text-balance">{title}</h1>
        {description && <p className="mt-1 max-w-2xl text-pretty text-quiet">{description}</p>}
      </div>
      {(actions || docs) && (
        <div className="flex flex-wrap items-center gap-2">
          {docs && (
            <wa-button size="s" appearance="outlined" href={docs} target="_blank" rel="noopener">
              <FontAwesomeIcon slot="start" icon={faBookOpen} />
              Docs
            </wa-button>
          )}
          {actions}
        </div>
      )}
    </header>
  );
}

export function Section({
  title,
  description,
  actions,
  children,
  flush = false,
}: {
  title?: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  flush?: boolean;
}) {
  return (
    <wa-card className="mb-6 w-full" data-flush={flush ? "" : undefined}>
      {(title || actions) && (
        <div
          slot="header"
          className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 py-1"
        >
          <div className="min-w-0 flex-1 basis-64">
            {title && <h2 className="font-semibold">{title}</h2>}
            {description && <p className="mt-0.5 max-w-2xl text-sm text-quiet">{description}</p>}
          </div>
          {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
        </div>
      )}
      {children}
    </wa-card>
  );
}

export function EmptyState({
  icon,
  title,
  children,
  action,
}: {
  icon: IconDefinition;
  title: string;
  children?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="enter flex flex-col items-center px-6 py-12 text-center">
      <span className="mb-4 flex size-12 items-center justify-center bg-brand-quiet text-brand-text">
        <FontAwesomeIcon icon={icon} className="size-5" />
      </span>
      <h3 className="font-semibold">{title}</h3>
      {children && <p className="mt-1 max-w-md text-sm text-pretty text-quiet">{children}</p>}
      {action && <div className="mt-5">{action}</div>}
    </div>
  );
}

export function Stat({
  label,
  value,
  hint,
}: {
  label: string;
  value: ReactNode;
  hint?: ReactNode;
}) {
  return (
    <wa-card className="w-full">
      <div className="text-sm text-quiet">{label}</div>
      <div className="mt-1 text-2xl font-semibold tabular-nums">{value}</div>
      {hint && <div className="mt-1 text-xs text-quiet">{hint}</div>}
    </wa-card>
  );
}

export function Definition({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="grid gap-1 py-3 sm:grid-cols-[12rem_1fr] sm:gap-4">
      <dt className="text-sm text-quiet">{term}</dt>
      <dd className="min-w-0 text-sm">{children}</dd>
    </div>
  );
}

export function ActionRow({
  term,
  children,
  actions,
}: {
  term: string;
  children: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 py-3">
      <div className="grid min-w-0 flex-1 basis-72 gap-1 sm:grid-cols-[12rem_1fr] sm:gap-4">
        <span className="text-sm text-quiet">{term}</span>
        <span className="min-w-0 text-sm">{children}</span>
      </div>
      {actions && <span className="flex flex-wrap gap-2">{actions}</span>}
    </li>
  );
}
