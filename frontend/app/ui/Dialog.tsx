import "@awesome.me/webawesome-pro/dist/components/dialog/dialog.js";
import type { ReactNode } from "react";

const FIELDS =
  "wa-input, wa-textarea, wa-select, wa-combobox, wa-radio-group, wa-checkbox, wa-switch, wa-number-input, input, textarea, select";

type Field = HTMLElement & { disabled?: boolean; readonly?: boolean; readOnly?: boolean };

function firstField(dialog: HTMLElement) {
  return Array.from(dialog.querySelectorAll<Field>(FIELDS)).find(
    (field) =>
      !field.disabled &&
      !field.readonly &&
      !field.readOnly &&
      field.closest("[slot='footer'], [hidden]") === null,
  );
}

export function Dialog({
  label,
  open,
  wide = false,
  shownOnce = false,
  onClose,
  onClosed,
  children,
}: {
  label: string;
  open: boolean;
  wide?: boolean;
  shownOnce?: boolean;
  onClose: () => void;
  onClosed?: () => void;
  children: ReactNode;
}) {
  return (
    <wa-dialog
      label={label}
      open={open}
      data-wide={wide ? "" : undefined}
      data-shown-once={shownOnce ? "" : undefined}
      onwa-show={(event: Event) => {
        if (event.target !== event.currentTarget) return;
        const dialog = event.currentTarget as HTMLElement;
        for (const stale of dialog.querySelectorAll("[autofocus]")) {
          stale.removeAttribute("autofocus");
        }
        firstField(dialog)?.setAttribute("autofocus", "");
      }}
      onwa-hide={(event: Event) => {
        if (event.target !== event.currentTarget) return;
        if (shownOnce && open) event.preventDefault();
        else onClose();
      }}
      onwa-after-hide={(event: Event) => {
        if (event.target === event.currentTarget) onClosed?.();
      }}
    >
      {children}
    </wa-dialog>
  );
}
