import { faTerminal } from "@fortawesome/sharp-regular-svg-icons/faTerminal";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { Link } from "react-router";
import { useLocalMode } from "./context";

export function LocalModeBanner({ log }: { log?: { to: string; label: string } }) {
  if (!useLocalMode()) return null;
  return (
    <div
      role="note"
      className="flex flex-wrap items-center gap-x-3 gap-y-0.5 bg-warning-quiet px-4 py-1.5 text-sm text-warning-text line-b sm:px-6"
    >
      <FontAwesomeIcon icon={faTerminal} className="size-3.5 shrink-0" />
      <span className="font-medium">Local mode: emails are logged, not sent</span>
      {log && (
        <Link to={log.to} className="ml-auto font-medium underline">
          {log.label}
        </Link>
      )}
    </div>
  );
}
