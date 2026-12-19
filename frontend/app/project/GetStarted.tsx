import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useQuery } from "@connectrpc/connect-query";
import { faBookOpen } from "@fortawesome/sharp-regular-svg-icons/faBookOpen";
import { faCircle } from "@fortawesome/sharp-regular-svg-icons/faCircle";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useMemo } from "react";
import { Link, useNavigate } from "react-router";
import { useProject, type EmailFate } from "~/dashboard/context";
import { QUARTER, analyticsWindow } from "~/data/range";
import { ApiKeyService } from "~/gen/emailauthn/admin/v1/api_key_service_pb";
import { AnalyticsService } from "~/gen/emailauthn/dashboard/v1/analytics_service_pb";
import { DOCS_QUICKSTART_PATH, signInCommand } from "~/site";
import { CodeBlock } from "~/ui/CodeBlock";
import { Section } from "~/ui/Page";

type Step = { title: string; detail: string; done: boolean; to?: string; action?: string };

const emailGoes: Record<EmailFate, string> = {
  logged:
    "The email is logged, not sent: it is kept in the email log and written to the server's log.",
  captured: "The email is captured in the email log, not sent.",
  sent: "The email goes to the real address, through your provider.",
};

export function useSetupSteps(fate: EmailFate): Step[] | undefined {
  const { project } = useProject();
  const window = useMemo(() => analyticsWindow(QUARTER), []);
  const keys = useQuery(ApiKeyService.method.listApiKeys, {
    parent: project.name,
    showRevoked: false,
  });
  const history = useQuery(AnalyticsService.method.getAnalytics, {
    parent: project.name,
    ...window,
  });
  if (!keys.data || !history.data) return undefined;
  const steps: Step[] = [
    {
      title: "Create an API key",
      detail: "A secret key lets your backend call the API.",
      done: keys.data.apiKeys.length > 0,
      to: "keys",
      action: "Create a key",
    },
    {
      title: "Register a redirect URI",
      detail: "Where a magic link sends the user. Without one, emails carry a code and no link.",
      done: project.redirectUris.length > 0,
      to: "keys",
      action: "Add a redirect URI",
    },
    {
      title: "Send a first challenge",
      detail: `Run the request below with a secret key. ${emailGoes[fate]}`,
      done: (history.data.summary?.totals?.challengesCreated ?? 0n) > 0n,
    },
  ];
  return steps.every((step) => step.done) ? undefined : steps;
}

export function Checklist({ steps }: { steps: Step[] }) {
  const navigate = useNavigate();
  const done = steps.filter((step) => step.done).length;
  return (
    <Section title="Set up this project" description={`${done} of ${steps.length} done.`} flush>
      <ol className="divide-y divide-line">
        {steps.map((step) => (
          <li key={step.title} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3.5">
            <FontAwesomeIcon
              icon={step.done ? faCircleCheck : faCircle}
              className={`size-5 shrink-0 ${step.done ? "text-success-text" : "text-quiet"}`}
            />
            <div className="min-w-0 flex-1 basis-56">
              <div className="font-medium">
                {step.title}
                <span className="sr-only">{step.done ? " (done)" : " (to do)"}</span>
              </div>
              <p className="text-sm text-quiet">{step.detail}</p>
            </div>
            {!step.done && step.to && (
              <wa-button size="s" appearance="outlined" onClick={() => navigate(step.to ?? "")}>
                {step.action}
              </wa-button>
            )}
          </li>
        ))}
      </ol>
    </Section>
  );
}

export function TryIt({ apiUri, fate }: { apiUri: string; fate: EmailFate }) {
  return (
    <Section title="Try it" description={`Start a sign-in with a secret key. ${emailGoes[fate]}`}>
      <CodeBlock
        code={signInCommand(apiUri, "$EMAILAUTHN_SECRET_KEY", "you@example.com")}
        label="curl command"
      />
      <p className="mt-3 text-sm text-quiet">
        Then pass the code from the email to AdvanceFlow to get the user and a session.
      </p>
      <div className="mt-4 flex flex-wrap items-center gap-x-5 gap-y-3">
        <wa-button
          size="s"
          appearance="outlined"
          href={DOCS_QUICKSTART_PATH}
          target="_blank"
          rel="noopener"
        >
          <FontAwesomeIcon slot="start" icon={faBookOpen} />
          Read the docs
        </wa-button>
        <Link to="emails" className="text-sm font-medium text-brand-text hover:underline">
          Open the email log
        </Link>
      </div>
    </Section>
  );
}
