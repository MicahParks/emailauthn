import { faMoon } from "@fortawesome/sharp-regular-svg-icons/faMoon";
import { faSunBright } from "@fortawesome/sharp-regular-svg-icons/faSunBright";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { toggleScheme } from "./theme";

export function SchemeToggle({ className = "" }: { className?: string }) {
  return (
    <button
      type="button"
      className={`scheme-toggle button button-s size-9 min-h-0 shrink-0 px-0 ${className}`}
      onClick={toggleScheme}
    >
      <FontAwesomeIcon icon={faMoon} className="dark:hidden" />
      <FontAwesomeIcon icon={faSunBright} className="hidden dark:block" />
      <span className="sr-only dark:hidden">Dark mode</span>
      <span className="sr-only hidden dark:block">Light mode</span>
    </button>
  );
}
