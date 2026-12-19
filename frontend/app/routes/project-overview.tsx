import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { useQuery } from "@connectrpc/connect-query";
import { faInboxIn } from "@fortawesome/sharp-regular-svg-icons/faInboxIn";
import { faTerminal } from "@fortawesome/sharp-regular-svg-icons/faTerminal";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { keepPreviousData } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { Link } from "react-router";
import { useEmailFate, useInstanceUrls, useProject } from "~/dashboard/context";
import { ANALYTICS_RANGES, analyticsRange, analyticsWindow } from "~/data/range";
import { AnalyticsService } from "~/gen/emailauthn/dashboard/v1/analytics_service_pb";
import { AgentSetup } from "~/project/AgentSetup";
import { Analytics } from "~/project/Analytics";
import { Checklist, TryIt, useSetupSteps } from "~/project/GetStarted";
import { PAGE_DOCS } from "~/site";
import { PageHeader } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Segmented } from "~/ui/Segmented";

export default function ProjectOverview() {
  const { project } = useProject();
  const { apiUri } = useInstanceUrls();
  const fate = useEmailFate(project);
  const capturing = fate !== "sent";
  const [rangeId, setRangeId] = useState("7d");
  const range = analyticsRange(rangeId);
  const window = useMemo(() => analyticsWindow(range), [range]);
  const analytics = useQuery(
    AnalyticsService.method.getAnalytics,
    { parent: project.name, ...window },
    { placeholderData: keepPreviousData },
  );
  const steps = useSetupSteps(fate);
  const start = (
    <>
      <TryIt apiUri={apiUri} fate={fate} />
      <AgentSetup />
    </>
  );

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.overview}
        title="Overview"
        description={`Sign-in activity for ${project.displayName}.`}
        actions={
          <Segmented
            label="Time range"
            size="s"
            labelHidden
            value={rangeId}
            choices={ANALYTICS_RANGES.map((option) => [option.id, option.label])}
            onChange={setRangeId}
          />
        }
      />
      {fate === "logged" && (
        <wa-callout variant="neutral" size="s" className="mb-6">
          <FontAwesomeIcon slot="icon" icon={faTerminal} />
          <strong className="font-medium">This project's emails are logged, not sent.</strong> The
          instance runs in local mode, so every email is kept in the{" "}
          <Link to="emails" className="font-medium text-brand-text underline">
            email log
          </Link>{" "}
          with its code and link, and written to the server's log
          {project.capturesEmail ? "." : ", whatever its email provider."}
        </wa-callout>
      )}
      {fate === "captured" && (
        <wa-callout variant="neutral" size="s" className="mb-6">
          <FontAwesomeIcon slot="icon" icon={faInboxIn} />
          <strong className="font-medium">This project captures its email.</strong> It has no email
          provider, so every email is kept in the{" "}
          <Link to="emails" className="font-medium text-brand-text underline">
            email log
          </Link>{" "}
          with its code and link instead of being sent.{" "}
          <Link to="provider" className="font-medium text-brand-text underline">
            Connect a provider
          </Link>{" "}
          when you are ready to send real email.
        </wa-callout>
      )}
      {steps && <Checklist steps={steps} />}
      {steps && start}
      <QueryView query={analytics} rows={4}>
        {(data) => (
          <div
            className={`transition-opacity ${analytics.isPlaceholderData ? "opacity-60" : ""}`}
            aria-busy={analytics.isPlaceholderData}
          >
            <Analytics
              data={data}
              range={
                ANALYTICS_RANGES.find((option) => option.buckets === data.points.length) ?? range
              }
              capturing={capturing}
            />
          </div>
        )}
      </QueryView>
      {!steps && start}
    </>
  );
}
