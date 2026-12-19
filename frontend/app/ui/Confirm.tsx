import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useEffect, useState, type ReactNode } from "react";
import { Dialog } from "./Dialog";
import { inputValue } from "./form";

export function Confirm({
  open,
  title,
  children,
  confirmLabel,
  danger = false,
  typeToConfirm,
  pending = false,
  onConfirm,
  onClose,
}: {
  open: boolean;
  title: string;
  children: ReactNode;
  confirmLabel: string;
  danger?: boolean;
  typeToConfirm?: string;
  pending?: boolean;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const [typed, setTyped] = useState("");
  useEffect(() => {
    if (!open) setTyped("");
  }, [open]);
  const blocked = typeToConfirm !== undefined && typed.trim() !== typeToConfirm;
  return (
    <Dialog label={title} open={open} onClose={onClose}>
      <div className="text-sm text-pretty">{children}</div>
      {typeToConfirm !== undefined && (
        <wa-input
          className="mt-4"
          label={`Type ${typeToConfirm} to confirm`}
          value={typed}
          autocomplete="off"
          onInput={(event) => setTyped(inputValue(event))}
        />
      )}
      <wa-button slot="footer" appearance="outlined" onClick={onClose}>
        Cancel
      </wa-button>
      <wa-button
        slot="footer"
        variant={danger ? "danger" : "brand"}
        disabled={blocked || pending}
        loading={pending}
        onClick={onConfirm}
      >
        {confirmLabel}
      </wa-button>
    </Dialog>
  );
}
