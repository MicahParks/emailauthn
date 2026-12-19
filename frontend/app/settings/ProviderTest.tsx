import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useMutation } from "@connectrpc/connect-query";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { faPaperPlane } from "@fortawesome/sharp-regular-svg-icons/faPaperPlane";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState, type FormEvent } from "react";
import { errorMessage } from "~/api/transport";
import { useAccount, useEmailFate, useProject, useRefresh } from "~/dashboard/context";
import type { EmailProvider } from "~/gen/emailauthn/admin/v1/email_provider_pb";
import { EmailProviderService } from "~/gen/emailauthn/admin/v1/email_provider_service_pb";
import { inputValue } from "~/ui/form";
import { Section } from "~/ui/Page";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

export function ProviderTest({ provider }: { provider: EmailProvider }) {
  const { project, isAdmin } = useProject();
  const account = useAccount();
  const refresh = useRefresh();
  const local = useEmailFate(project) === "logged";
  const [typed, setTyped] = useState<string | null>(null);
  const to = typed ?? account.data?.account?.email ?? "";

  const send = useMutation(EmailProviderService.method.sendTestEmail, {
    onSuccess: async () => {
      await refresh();
      toast.success(local ? `Test email to ${to} logged, not sent.` : `Test email sent to ${to}.`);
    },
  });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (send.isPending) return;
    send.mutate({ name: provider.name, to });
  };

  return (
    <Section
      title="Test email"
      description={
        local
          ? "Local mode: this project's sign-in email, with a sample code, is logged, not sent, so it cannot verify the saved provider."
          : "Sends this project's sign-in email, with a sample code, through the saved provider."
      }
      actions={
        provider.verifyTime ? (
          <wa-badge variant="success" appearance="filled-outlined">
            <FontAwesomeIcon slot="start" icon={faCircleCheck} />
            Verified
          </wa-badge>
        ) : (
          <wa-badge variant="warning" appearance="filled-outlined">
            <FontAwesomeIcon slot="start" icon={faTriangleExclamation} />
            Unverified
          </wa-badge>
        )
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm text-quiet">
          {provider.verifyTime ? (
            <>
              The provider accepted a test email <Time value={provider.verifyTime} />.
            </>
          ) : (
            "No test email has gone through since the provider was last changed."
          )}
        </p>
        {isAdmin && (
          <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
            <wa-input
              className="min-w-0 flex-1 basis-64 sm:max-w-sm"
              label="Send to"
              type="email"
              required
              value={to}
              onInput={(event) => setTyped(inputValue(event))}
            />
            <wa-button type="submit" appearance="outlined" loading={send.isPending}>
              <FontAwesomeIcon slot="start" icon={faPaperPlane} />
              {local ? "Log a test email" : "Send a test email"}
            </wa-button>
          </form>
        )}
        {send.error && (
          <wa-callout variant="danger" size="s">
            <strong className="font-medium">
              The test email was not {local ? "logged" : "sent"}.
            </strong>{" "}
            <span className="break-words">{errorMessage(send.error)}</span>
          </wa-callout>
        )}
      </div>
    </Section>
  );
}
