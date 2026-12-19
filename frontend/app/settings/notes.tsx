import { faEye } from "@fortawesome/sharp-regular-svg-icons/faEye";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useProject } from "~/dashboard/context";

export function AdminNote() {
  const { isAdmin } = useProject();
  if (isAdmin) return null;
  return (
    <p className="mb-6 flex items-start gap-2.5 text-sm text-quiet">
      <FontAwesomeIcon icon={faEye} className="mt-1 size-3.5 shrink-0" />
      You can view these settings. A project admin can change them.
    </p>
  );
}
