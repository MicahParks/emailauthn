import "@awesome.me/webawesome-pro/dist/components/tab/tab.js";
import "@awesome.me/webawesome-pro/dist/components/tab-group/tab-group.js";
import "@awesome.me/webawesome-pro/dist/components/tab-panel/tab-panel.js";
import { useQuery } from "@connectrpc/connect-query";
import { faDesktop } from "@fortawesome/sharp-regular-svg-icons/faDesktop";
import { faMobileScreen } from "@fortawesome/sharp-regular-svg-icons/faMobileScreen";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { keepPreviousData } from "@tanstack/react-query";
import { useState } from "react";
import { formatInstant } from "~/api/time";
import { EmailStatus } from "~/gen/emailauthn/admin/v1/email_message_pb";
import { EmailMessageService } from "~/gen/emailauthn/admin/v1/email_message_service_pb";
import { EmailMessageService as SystemEmailMessageService } from "~/gen/emailauthn/dashboard/v1/email_message_service_pb";
import { CodeBlock } from "./CodeBlock";
import { CopyValue } from "./CopyValue";
import { emailPurposeLabel, isInvitation, type LoggedEmail } from "./EmailStatus";
import { Definition } from "./Page";
import { inertEmail } from "./PreviewFrame";
import { QueryView } from "./Query";
import { Segmented } from "./Segmented";

function Captured({
  email,
  width,
  onWidth,
}: {
  email: LoggedEmail;
  width: string;
  onWidth: (width: string) => void;
}) {
  if (email.html === "") {
    return (
      <p className="mt-3 text-sm text-quiet">
        {email.status === EmailStatus.CAPTURED
          ? "The developer role and above can read a captured email's code, link, and body."
          : "Only a captured email keeps its body, code, and link. This one was handed to the provider."}
      </p>
    );
  }
  return (
    <>
      <dl className="mt-3 divide-y divide-line line-y">
        <Definition term="Code">
          {email.code ? (
            <CopyValue value={email.code} label="code" />
          ) : (
            <span className="text-quiet">
              {isInvitation(email)
                ? "None. An invitation carries a link and no code."
                : "None. This email's preset is link only."}
            </span>
          )}
        </Definition>
        <Definition term="Link">
          {email.link ? (
            <CopyValue value={email.link} label="link" wrap />
          ) : (
            <span className="text-quiet">
              None. A link needs a registered redirect URI and a preset that includes one.
            </span>
          )}
        </Definition>
      </dl>
      <wa-tab-group className="mt-2">
        <wa-tab panel="html">HTML</wa-tab>
        <wa-tab panel="text">Plain text</wa-tab>
        <wa-tab-panel name="html" className="[--padding:var(--wa-space-m)_0_0]">
          <Segmented
            className="mb-3"
            label="Preview width"
            value={width}
            choices={[
              [
                "desktop",
                <>
                  <FontAwesomeIcon icon={faDesktop} className="mr-2" />
                  Desktop
                </>,
              ],
              [
                "phone",
                <>
                  <FontAwesomeIcon icon={faMobileScreen} className="mr-2" />
                  Phone
                </>,
              ],
            ]}
            size="s"
            labelHidden
            onChange={onWidth}
          />
          <iframe
            title={`Rendered email: ${email.subject}`}
            sandbox=""
            srcDoc={inertEmail(email.html)}
            className={`mx-auto block h-144 w-full line ${width === "phone" ? "max-w-94" : ""}`}
          />
        </wa-tab-panel>
        <wa-tab-panel name="text" className="[--padding:var(--wa-space-m)_0_0]">
          <CodeBlock code={email.text} label="plain-text email" />
        </wa-tab-panel>
      </wa-tab-group>
    </>
  );
}

type EmailQuery = {
  data: { emailMessage?: LoggedEmail } | undefined;
  error: unknown;
  isPending: boolean;
  refetch: () => unknown;
};

function Preview({ message }: { message: EmailQuery }) {
  const [width, setWidth] = useState("desktop");
  return (
    <QueryView query={message} rows={6}>
      {(data) => {
        const email = data.emailMessage;
        if (!email) return null;
        return (
          <article className="p-5" aria-label={`Email to ${email.to}`}>
            <h2 className="text-lg font-semibold text-balance">{email.subject}</h2>
            <p className="mt-1 text-sm text-quiet">
              To <span className="break-all text-body">{email.to}</span>,{" "}
              {formatInstant(email.createTime)}. {emailPurposeLabel(email.purpose)}, locale{" "}
              {email.locale}.
            </p>
            <Captured email={email} width={width} onWidth={setWidth} />
          </article>
        );
      }}
    </QueryView>
  );
}

const showLastWhileLoading = { placeholderData: keepPreviousData };

export function CapturedEmail({ name }: { name: string }) {
  return (
    <Preview
      message={useQuery(EmailMessageService.method.getEmailMessage, { name }, showLastWhileLoading)}
    />
  );
}

export function SystemCapturedEmail({ name }: { name: string }) {
  return (
    <Preview
      message={useQuery(
        SystemEmailMessageService.method.getSystemEmailMessage,
        { name },
        showLastWhileLoading,
      )}
    />
  );
}
