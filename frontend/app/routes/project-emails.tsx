import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useInfiniteQuery } from "@connectrpc/connect-query";
import { faEnvelope } from "@fortawesome/sharp-regular-svg-icons/faEnvelope";
import { faEnvelopeOpenText } from "@fortawesome/sharp-regular-svg-icons/faEnvelopeOpenText";
import { useNavigate } from "react-router";
import { useEmailFate, useProject, type EmailFate } from "~/dashboard/context";
import { EmailMessageService } from "~/gen/emailauthn/admin/v1/email_message_service_pb";
import { EmailLog, emailListOptions, useEmailListInput } from "~/ui/EmailLog";
import { CapturedEmail } from "~/ui/CapturedEmail";
import { EmptyState, PageHeader } from "~/ui/Page";
import { PAGE_DOCS } from "~/site";

const descriptions: Record<EmailFate, string> = {
  logged:
    "Local mode: this project's emails are logged, not sent. Each one is kept here, whole, and written to the server's log.",
  captured:
    "This project has no email provider, so its emails are captured here, whole, instead of being sent.",
  sent: "Every email this project sent through your provider, and what happened to it.",
};

export default function ProjectEmails() {
  const { project } = useProject();
  const navigate = useNavigate();
  const fate = useEmailFate(project);
  const whole = fate !== "sent";
  const emails = useInfiniteQuery(
    EmailMessageService.method.listEmailMessages,
    { parent: project.name, ...useEmailListInput(whole) },
    emailListOptions,
  );
  return (
    <>
      <PageHeader docs={PAGE_DOCS.emails} title="Email log" description={descriptions[fate]} />
      <EmailLog
        emails={emails}
        whole={whole}
        Preview={CapturedEmail}
        empty={
          whole ? (
            <EmptyState
              icon={faEnvelopeOpenText}
              title="No emails captured yet"
              action={
                <wa-button appearance="outlined" onClick={() => navigate("../keys")}>
                  Get an API key
                </wa-button>
              }
            >
              Start a sign-in with a secret key. Its email lands here with the code and the link,
              and nothing is sent to the address.
            </EmptyState>
          ) : (
            <EmptyState icon={faEnvelope} title="No emails sent yet">
              An email is logged here each time a sign-in sends one. Delivered, bounced, and
              complained come from your provider's webhook.
            </EmptyState>
          )
        }
      />
    </>
  );
}
