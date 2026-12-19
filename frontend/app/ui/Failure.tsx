import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { faArrowsRotate } from "@fortawesome/sharp-regular-svg-icons/faArrowsRotate";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState, type ReactNode } from "react";
import { errorMessage, errorReason } from "~/api/transport";
import { useRefresh } from "~/dashboard/context";
import { toast } from "./toast";

const REVEALED = "scroll-mt-20 scroll-mb-4";

function reveal(notice: HTMLElement | null) {
  if (notice) requestAnimationFrame(() => notice.scrollIntoView({ block: "nearest" }));
}

function revealWithFocus(notice: HTMLElement | null) {
  if (!notice) return;
  requestAnimationFrame(() => {
    notice.scrollIntoView({ block: "nearest" });
    if (document.activeElement === document.body) notice.querySelector("wa-button")?.focus();
  });
}

export function isStale(error: unknown): boolean {
  return errorReason(error) === "ETAG_MISMATCH";
}

function ChangedElsewhere({
  what,
  edits,
  onReloaded,
  className,
}: {
  what: string;
  edits: boolean;
  onReloaded: () => void;
  className: string;
}) {
  const refresh = useRefresh();
  const [reloading, setReloading] = useState(false);
  const reload = async () => {
    setReloading(true);
    try {
      await refresh();
      onReloaded();
    } finally {
      setReloading(false);
    }
  };
  return (
    <wa-callout
      ref={revealWithFocus}
      variant="warning"
      size="s"
      role="alert"
      className={`${REVEALED} ${className}`}
    >
      <FontAwesomeIcon slot="icon" icon={faArrowsRotate} />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="min-w-0 flex-1 basis-64 text-pretty">
          <strong className="font-medium">{what} changed elsewhere.</strong>{" "}
          {edits
            ? "Someone saved a change after this page loaded, so yours was not saved. Reloading shows the latest and discards your edits."
            : "Someone saved a change after this page loaded, so nothing was changed. Reload to see the latest, then try again."}
        </span>
        <wa-button size="s" appearance="outlined" loading={reloading} onClick={reload}>
          Reload
        </wa-button>
      </div>
    </wa-callout>
  );
}

export function Failure({
  error,
  message,
  what,
  onReloaded,
  className = "",
}: {
  error: unknown;
  message?: ReactNode;
  what?: string;
  onReloaded?: () => void;
  className?: string;
}) {
  if (!error) return null;
  if (what && onReloaded && isStale(error)) {
    return <ChangedElsewhere what={what} edits onReloaded={onReloaded} className={className} />;
  }
  return (
    <wa-callout
      ref={reveal}
      variant="danger"
      size="s"
      role="alert"
      className={`shake ${REVEALED} ${className}`}
    >
      {message || errorMessage(error)}
    </wa-callout>
  );
}

export function useChangedElsewhere(
  what: string,
  className = "mb-6",
): { notice: ReactNode; onError: (error: unknown) => void } {
  const [stale, setStale] = useState(false);
  return {
    notice: stale && (
      <ChangedElsewhere
        what={what}
        edits={false}
        onReloaded={() => setStale(false)}
        className={className}
      />
    ),
    onError: (error) => {
      if (isStale(error)) setStale(true);
      else toast.error(error);
    },
  };
}
