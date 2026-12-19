import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useState, type ReactNode } from "react";
import { Confirm } from "~/ui/Confirm";
import { useChangedElsewhere } from "~/ui/Failure";
import { Section } from "~/ui/Page";

export function ResetSection({
  what,
  title,
  description,
  confirmTitle,
  children,
  pending,
  onReset,
}: {
  what: string;
  title: string;
  description: string;
  confirmTitle: string;
  children: ReactNode;
  pending: boolean;
  onReset: (handlers: { onSuccess: () => void; onError: (error: unknown) => void }) => void;
}) {
  const [confirming, setConfirming] = useState(false);
  const changed = useChangedElsewhere(what);
  const close = () => setConfirming(false);
  return (
    <>
      {changed.notice}
      <Section title={title} description={description}>
        <wa-button variant="danger" appearance="outlined" onClick={() => setConfirming(true)}>
          Reset to defaults
        </wa-button>
      </Section>
      <Confirm
        open={confirming}
        title={confirmTitle}
        confirmLabel="Reset to defaults"
        danger
        pending={pending}
        onConfirm={() =>
          onReset({
            onSuccess: close,
            onError: (error) => {
              close();
              changed.onError(error);
            },
          })
        }
        onClose={close}
      >
        {children}
      </Confirm>
    </>
  );
}
