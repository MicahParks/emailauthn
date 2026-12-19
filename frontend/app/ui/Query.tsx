import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/skeleton/skeleton.js";
import { faLock } from "@fortawesome/sharp-regular-svg-icons/faLock";
import type { ReactNode } from "react";
import { errorMessage, isDenied } from "~/api/transport";
import { EmptyState } from "./Page";

export type QueryState<T> = {
  data: T | undefined;
  error: unknown;
  isPending: boolean;
  refetch: () => unknown;
};

export function Loading({ rows = 3 }: { rows?: number }) {
  return (
    <div className="flex flex-col gap-3 p-5" aria-busy="true" aria-label="Loading">
      {Array.from({ length: rows }, (_, index) => (
        <wa-skeleton key={index} effect="sheen" style={{ width: `${90 - index * 15}%` }} />
      ))}
    </div>
  );
}

export function Failed({ error, retry }: { error: unknown; retry?: () => unknown }) {
  return (
    <wa-callout variant="danger" className="shake m-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span>{errorMessage(error)}</span>
        {retry && (
          <wa-button size="s" appearance="outlined" onClick={() => retry()}>
            Try again
          </wa-button>
        )}
      </div>
    </wa-callout>
  );
}

function Denied({ error }: { error: unknown }) {
  return (
    <EmptyState icon={faLock} title="Your role cannot open this">
      {errorMessage(error)} A project owner or admin can change your role under Team.
    </EmptyState>
  );
}

export function QueryView<T>({
  query,
  rows,
  denied,
  children,
}: {
  query: QueryState<T>;
  rows?: number;
  denied?: ReactNode;
  children: (data: T) => ReactNode;
}) {
  if (query.data !== undefined) return <>{children(query.data)}</>;
  if (query.isPending) return <Loading rows={rows} />;
  if (isDenied(query.error)) return <>{denied ?? <Denied error={query.error} />}</>;
  return <Failed error={query.error} retry={query.refetch} />;
}
