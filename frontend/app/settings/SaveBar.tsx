import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/card/card.js";
import type { ReactNode } from "react";
import { Failure, isStale } from "~/ui/Failure";

export function SaveBar({
  dirty,
  pending,
  error,
  message,
  what,
  onDiscard,
}: {
  dirty: boolean;
  pending: boolean;
  error: unknown;
  message?: ReactNode;
  what: string;
  onDiscard: () => void;
}) {
  if (!dirty) return null;
  return (
    <wa-card className="pop sticky bottom-4 z-10 mb-6 w-full">
      <div className="flex flex-col gap-3">
        <Failure error={error} message={message} what={what} onReloaded={onDiscard} />
        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="text-sm text-quiet">You have unsaved changes.</span>
          <div className="flex flex-wrap gap-2">
            <wa-button appearance="outlined" disabled={pending} onClick={onDiscard}>
              Discard
            </wa-button>
            <wa-button type="submit" variant="brand" loading={pending} disabled={isStale(error)}>
              Save changes
            </wa-button>
          </div>
        </div>
      </div>
    </wa-card>
  );
}
