import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/dropdown/dropdown.js";
import "@awesome.me/webawesome-pro/dist/components/dropdown-item/dropdown-item.js";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { faEllipsis } from "@fortawesome/sharp-regular-svg-icons/faEllipsis";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { dropdownValue } from "./dropdown";

export function RowMenu<T extends string>({
  label,
  items,
  onSelect,
}: {
  label: string;
  items: readonly { value: T; label: string; icon: IconDefinition; danger?: boolean }[];
  onSelect: (value: T) => void;
}) {
  return (
    <wa-dropdown
      placement="bottom-end"
      onwa-select={(event: Event) => onSelect(dropdownValue(event) as T)}
    >
      <wa-button slot="trigger" size="s" appearance="outlined">
        <FontAwesomeIcon icon={faEllipsis} />
        <span className="sr-only">{label}</span>
      </wa-button>
      {items.map((item) => (
        <wa-dropdown-item
          key={item.value}
          value={item.value}
          variant={item.danger ? "danger" : undefined}
        >
          <FontAwesomeIcon slot="icon" icon={item.icon} />
          {item.label}
        </wa-dropdown-item>
      ))}
    </wa-dropdown>
  );
}
