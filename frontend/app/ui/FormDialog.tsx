import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import type { DescMessage, DescMethodUnary, MessageShape } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import { useRef, type ReactNode } from "react";
import { useRefresh } from "~/dashboard/context";
import { Dialog } from "./Dialog";
import { isStale } from "./Failure";
import { toast } from "./toast";

export function FormDialog({
  label,
  open,
  submitLabel,
  pending,
  disabled,
  gap = "gap-5",
  action,
  outside,
  onSubmit,
  onClose,
  children,
}: {
  label: string;
  open: boolean;
  submitLabel: string;
  pending: boolean;
  disabled?: boolean;
  gap?: "gap-4" | "gap-5";
  action?: ReactNode;
  outside?: ReactNode;
  onSubmit: () => void;
  onClose: () => void;
  children: ReactNode;
}) {
  const form = useRef<HTMLFormElement>(null);
  const column = `flex flex-col ${gap}`;
  const fields = (
    <form
      ref={form}
      onSubmit={(event) => {
        event.preventDefault();
        if (!pending) onSubmit();
      }}
      className={column}
    >
      {children}
    </form>
  );
  return (
    <Dialog label={label} open={open} onClose={onClose}>
      {outside ? (
        <div className={column}>
          {fields}
          {outside}
        </div>
      ) : (
        fields
      )}
      <wa-button slot="footer" appearance="outlined" onClick={onClose}>
        Cancel
      </wa-button>
      {action || (
        <wa-button
          slot="footer"
          variant="brand"
          loading={pending}
          disabled={disabled}
          onClick={() => form.current?.requestSubmit()}
        >
          {submitLabel}
        </wa-button>
      )}
    </Dialog>
  );
}

export function useResourceSave<
  CreateIn extends DescMessage,
  Created extends DescMessage,
  UpdateIn extends DescMessage,
  Updated extends DescMessage,
>(
  create: DescMethodUnary<CreateIn, Created>,
  update: DescMethodUnary<UpdateIn, Updated>,
  {
    saved,
    onCreated,
    onClose,
  }: {
    saved: string;
    onCreated: (response: MessageShape<Created>) => void;
    onClose: () => void;
  },
) {
  const refresh = useRefresh();
  const creating = useMutation(create, {
    onSuccess: async (response) => {
      await refresh();
      onCreated(response);
    },
  });
  const updating = useMutation(update, {
    onSuccess: async () => {
      await refresh();
      onClose();
      toast.success(saved);
    },
  });
  const failure = creating.error ?? updating.error;
  return {
    create: creating.mutate,
    update: updating.mutate,
    failure,
    stale: isStale(failure),
    pending: creating.isPending || updating.isPending,
    reset: () => {
      creating.reset();
      updating.reset();
    },
  };
}
