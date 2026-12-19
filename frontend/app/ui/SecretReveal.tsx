import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import type { ReactNode } from "react";
import { CopyValue } from "./CopyValue";
import { Dialog } from "./Dialog";

export function ShownOnce({ secret, label }: { secret: string; label: string }) {
  return (
    <>
      <wa-callout variant="warning" size="s">
        Copy it now. It is shown this once and cannot be read back.
      </wa-callout>
      <CopyValue value={secret} label={label} wrap />
    </>
  );
}

export function SecretReveal({
  open,
  title,
  label,
  secret,
  children,
  onClose,
}: {
  open: boolean;
  title: string;
  label: string;
  secret: string;
  children?: ReactNode;
  onClose: () => void;
}) {
  return (
    <Dialog label={title} open={open} shownOnce onClose={onClose}>
      <div className="flex flex-col gap-4">
        <ShownOnce secret={secret} label={label} />
        {children}
      </div>
      <wa-button slot="footer" variant="brand" onClick={onClose}>
        I have copied it
      </wa-button>
    </Dialog>
  );
}
