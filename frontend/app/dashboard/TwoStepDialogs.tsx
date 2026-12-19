import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/copy-button/copy-button.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/qr-code/qr-code.js";
import { faDownload } from "@fortawesome/sharp-regular-svg-icons/faDownload";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useRef, type FormEvent, type ReactNode } from "react";
import { errorReason } from "~/api/transport";
import type { TotpEnrollment } from "~/gen/emailauthn/v1/totp_pb";
import { CopyValue } from "~/ui/CopyValue";
import { Dialog } from "~/ui/Dialog";
import { download } from "~/ui/Download";
import { inputValue } from "~/ui/form";
import { SignInAgainButton, SignInFailure, isStaleSignIn } from "./SignInAgain";

const refusals: Record<string, string> = {
  TOTP_INCORRECT: "That code is not right. Check your authenticator app and try again.",
  TOTP_ENROLLMENT_EXPIRED: "This setup took longer than 10 minutes. Start again with a new key.",
};

export function Ask({
  open,
  title,
  confirmLabel,
  danger = false,
  error,
  pending,
  stale,
  onConfirm,
  onClose,
  children,
}: {
  open: boolean;
  title: string;
  confirmLabel: string;
  danger?: boolean;
  error: unknown;
  pending: boolean;
  stale: string;
  onConfirm: () => void;
  onClose: () => void;
  children: ReactNode;
}) {
  return (
    <Dialog label={title} open={open} onClose={onClose}>
      <div className="flex flex-col gap-4 text-sm text-pretty">
        {children}
        <SignInFailure error={error} action={stale} refusals={refusals} />
      </div>
      <wa-button slot="footer" appearance="outlined" onClick={onClose}>
        Cancel
      </wa-button>
      {isStaleSignIn(error) ? (
        <SignInAgainButton />
      ) : (
        <wa-button
          slot="footer"
          variant={danger ? "danger" : "brand"}
          loading={pending}
          onClick={onConfirm}
        >
          {confirmLabel}
        </wa-button>
      )}
    </Dialog>
  );
}

export function EnrollDialog({
  open,
  replacing,
  enrollment,
  code,
  beginError,
  confirmError,
  starting,
  confirming,
  onCode,
  onStart,
  onConfirm,
  onClose,
  onClosed,
}: {
  open: boolean;
  replacing: boolean;
  enrollment: TotpEnrollment | undefined;
  code: string;
  beginError: unknown;
  confirmError: unknown;
  starting: boolean;
  confirming: boolean;
  onCode: (code: string) => void;
  onStart: () => void;
  onConfirm: () => void;
  onClose: () => void;
  onClosed: () => void;
}) {
  const form = useRef<HTMLFormElement>(null);
  const expired = errorReason(confirmError) === "TOTP_ENROLLMENT_EXPIRED";
  const stale = isStaleSignIn(beginError) || isStaleSignIn(confirmError);
  const action = replacing ? "An authenticator app is replaced" : "An authenticator app is set up";
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!confirming) onConfirm();
  };
  return (
    <Dialog
      label={replacing ? "Replace your authenticator app" : "Set up your authenticator app"}
      open={open}
      onClose={onClose}
      onClosed={onClosed}
    >
      {enrollment && !stale ? (
        <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
          <p className="text-sm text-pretty">
            Scan this code with your authenticator app, or enter the key by hand. Then type the code
            the app shows.
            {replacing && " The app you use now stops working once the new one is on."}
          </p>
          <wa-qr-code
            className="self-center bg-paper p-3 text-ink"
            value={enrollment.otpauthUri}
            label="QR code for your authenticator app"
            size={176}
            error-correction="M"
          />
          <div className="flex flex-col items-start gap-1">
            <span className="text-sm font-medium">Setup key</span>
            <CopyValue value={enrollment.secret} label="setup key" wrap />
          </div>
          <wa-input
            label="Code from the app"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength={6}
            required
            value={code}
            onInput={(event) => onCode(inputValue(event))}
          />
          <SignInFailure error={confirmError} action={action} refusals={refusals} />
        </form>
      ) : (
        <SignInFailure error={beginError ?? confirmError} action={action} refusals={refusals} />
      )}
      <wa-button slot="footer" appearance="outlined" onClick={onClose}>
        Cancel
      </wa-button>
      {stale ? (
        <SignInAgainButton />
      ) : expired ? (
        <wa-button slot="footer" variant="brand" loading={starting} onClick={onStart}>
          Start again
        </wa-button>
      ) : (
        <wa-button
          slot="footer"
          variant="brand"
          loading={confirming}
          onClick={() => form.current?.requestSubmit()}
        >
          {replacing ? "Replace app" : "Turn on"}
        </wa-button>
      )}
    </Dialog>
  );
}

export function RecoveryCodesDialog({
  codes,
  onClose,
  onClosed,
}: {
  codes: string[];
  onClose: () => void;
  onClosed: () => void;
}) {
  const list = codes.join("\n");
  return (
    <Dialog
      label="Save your recovery codes"
      open={codes.length > 0}
      shownOnce
      onClose={onClose}
      onClosed={onClosed}
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm text-pretty">
          Each code signs you in once if you lose your authenticator app. Keep them somewhere safe:
          they are not shown again.
        </p>
        <ul
          aria-label="Recovery codes"
          className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,20ch),1fr))] gap-x-6 gap-y-1.5 well px-4 py-3 font-mono text-[0.8125rem] whitespace-nowrap tabular-nums"
        >
          {codes.map((code) => (
            <li key={code}>{code}</li>
          ))}
        </ul>
        <div className="flex flex-wrap items-center gap-2">
          <wa-button
            size="s"
            appearance="outlined"
            onClick={() => download("recovery-codes.txt", `${list}\n`, "text/plain")}
          >
            <FontAwesomeIcon slot="start" icon={faDownload} />
            Download
          </wa-button>
          <wa-copy-button value={list} copy-label="Copy recovery codes" />
        </div>
      </div>
      <wa-button slot="footer" variant="brand" onClick={onClose}>
        I saved them
      </wa-button>
    </Dialog>
  );
}
