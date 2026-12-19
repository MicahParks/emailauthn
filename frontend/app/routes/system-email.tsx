import { useInfiniteQuery } from "@connectrpc/connect-query";
import { faEnvelopeOpenText } from "@fortawesome/sharp-regular-svg-icons/faEnvelopeOpenText";
import { faEnvelopes } from "@fortawesome/sharp-regular-svg-icons/faEnvelopes";
import { useInstanceAdmin, useLocalMode } from "~/dashboard/context";
import { InstanceAdminOnly } from "~/dashboard/InstanceAdminOnly";
import { EmailMessageService } from "~/gen/emailauthn/dashboard/v1/email_message_service_pb";
import { EmailLog, emailListOptions, useEmailListInput } from "~/ui/EmailLog";
import { SystemCapturedEmail } from "~/ui/CapturedEmail";
import { emailPurposeLabel, type LoggedEmail } from "~/ui/EmailStatus";
import { EmptyState, PageHeader } from "~/ui/Page";
import { PAGE_DOCS } from "~/site";

const kind = { heading: "Kind", cell: (email: LoggedEmail) => emailPurposeLabel(email.purpose) };

function Log({ local }: { local: boolean }) {
  const emails = useInfiniteQuery(
    EmailMessageService.method.listSystemEmailMessages,
    useEmailListInput(local),
    emailListOptions,
  );
  return (
    <EmailLog
      emails={emails}
      whole={local}
      Preview={SystemCapturedEmail}
      column={kind}
      empty={
        local ? (
          <EmptyState icon={faEnvelopeOpenText} title="No emails logged yet">
            A sign-in code or an invitation lands here, whole, each time the dashboard would send
            one. It is also written to the server's log, and never sent.
          </EmptyState>
        ) : (
          <EmptyState icon={faEnvelopes} title="No emails sent yet">
            A sign-in code or an invitation is listed here each time the dashboard sends one, with
            whether the provider accepted it. Its contents are not kept.
          </EmptyState>
        )
      }
    />
  );
}

export default function SystemEmail() {
  const admin = useInstanceAdmin();
  const local = useLocalMode() !== undefined;
  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.systemEmail}
        title="System email"
        description={
          local
            ? "Local mode: the dashboard's own emails, its sign-in codes and invitations, are logged, not sent. Each one is kept here, whole, and written to the server's log."
            : "The dashboard's own emails, its sign-in codes and invitations, and what happened to each. Their contents are not kept."
        }
      />
      {admin ? (
        <Log local={local} />
      ) : (
        <InstanceAdminOnly title="Only an instance admin reads this log">
          It holds the sign-in codes and invitations the dashboard sends. Each project's own email
          log is in its sidebar, open to its members.
        </InstanceAdminOnly>
      )}
    </>
  );
}
