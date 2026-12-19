import "@awesome.me/webawesome-pro/dist/components/details/details.js";
import { faChartLine } from "@fortawesome/sharp-regular-svg-icons/faChartLine";
import { useMemo } from "react";
import { formatCount, formatDuration, formatPercent, share } from "~/data/format";
import { bucketLabel, type AnalyticsRange } from "~/data/range";
import { AnalyticsInterval } from "~/gen/emailauthn/dashboard/v1/analytics_pb";
import type { GetAnalyticsResponse } from "~/gen/emailauthn/dashboard/v1/analytics_service_pb";
import { ChartBars, ChartKey, ChartTrend, type ChartBar, type ChartSeries } from "~/ui/Chart";
import { EmptyState, Section, Stat } from "~/ui/Page";
import { Row, Table, Td, Th } from "~/ui/Table";

function Breakdown({ bars }: { bars: (ChartBar & { note: string })[] }) {
  return (
    <dl className="mb-3 divide-y divide-line text-sm">
      {bars.map((bar) => (
        <div key={bar.label} className="flex items-center gap-2 py-1.5">
          <ChartKey color={bar.color} />
          <dt className="text-quiet">{bar.label}</dt>
          <dd className="ml-auto font-medium tabular-nums">{formatCount(bar.value)}</dd>
          <dd className="w-24 text-right text-quiet tabular-nums">{bar.note}</dd>
        </div>
      ))}
    </dl>
  );
}

export function Analytics({
  data,
  range,
  capturing,
}: {
  data: GetAnalyticsResponse;
  range: AnalyticsRange;
  capturing: boolean;
}) {
  const summary = data.summary;
  const totals = summary?.totals;
  const created = Number(totals?.challengesCreated ?? 0n);
  const byCode = Number(totals?.verifiedByCode ?? 0n);
  const byLink = Number(totals?.verifiedByLink ?? 0n);
  const verified = byCode + byLink;
  const sent = Number(totals?.emailsSent ?? 0n);
  const bounced = Number(totals?.emailsBounced ?? 0n);
  const hourly = range.interval === AnalyticsInterval.HOUR;

  const labels = useMemo(
    () => data.points.map((point) => bucketLabel(range, point.time)),
    [data.points, range],
  );
  const series = useMemo<ChartSeries[]>(
    () => [
      {
        label: "Created",
        color: "brand",
        values: data.points.map((point) => Number(point.challengesCreated)),
      },
      {
        label: "Verified",
        color: "success",
        values: data.points.map((point) => Number(point.verifiedByCode + point.verifiedByLink)),
      },
    ],
    [data.points],
  );
  const verifiedBars = useMemo(
    () => [
      { label: "By code", color: "success" as const, value: byCode, note: share(byCode, verified) },
      { label: "By link", color: "success" as const, value: byLink, note: share(byLink, verified) },
    ],
    [byCode, byLink, verified],
  );
  const sentLabel = capturing ? "Captured" : "Sent";
  const emailBars = useMemo(
    () => [
      {
        label: sentLabel,
        color: "brand" as const,
        value: sent,
        note: "",
      },
      {
        label: "Bounced",
        color: "warning" as const,
        value: bounced,
        note: sent > 0 ? `${share(bounced, sent)} of ${sentLabel.toLowerCase()}` : "",
      },
    ],
    [sentLabel, sent, bounced],
  );
  const peak = data.points.reduce(
    (best, point) => (point.challengesCreated > (best?.challengesCreated ?? 0n) ? point : best),
    data.points[0],
  );

  return (
    <>
      <div className="stagger mb-6 grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat
          label="Total users"
          value={formatCount(summary?.totalUsers ?? 0n)}
          hint={`${formatCount(totals?.usersCreated ?? 0n)} new in ${range.phrase}`}
        />
        <Stat
          label="Active users"
          value={formatCount(summary?.activeUsers ?? 0n)}
          hint={`Verified a challenge in ${range.phrase}`}
        />
        <Stat
          label="Verification rate"
          value={created > 0 ? formatPercent(summary?.verificationRate ?? 0) : "—"}
          hint={`${formatCount(verified)} of ${formatCount(created)} challenges verified`}
        />
        <Stat
          label="Median time to verify"
          value={verified > 0 ? formatDuration(summary?.medianTimeToVerify) : "—"}
          hint="From challenge created to verified"
        />
      </div>

      <Section
        title="Challenges"
        description={
          hourly
            ? "Created and verified per hour."
            : "Created and verified per day. Days are in UTC."
        }
      >
        {created + verified === 0 ? (
          <EmptyState icon={faChartLine} title={`No challenges in ${range.phrase}`}>
            Pick a longer range, or create a challenge and it appears here.
          </EmptyState>
        ) : (
          <>
            <ul className="mb-3 flex flex-wrap gap-x-6 gap-y-1 text-sm">
              {series.map((line) => (
                <li key={line.label} className="flex items-center gap-2">
                  <ChartKey color={line.color} line />
                  <span className="text-quiet">{line.label}</span>
                  <span className="font-medium tabular-nums">
                    {formatCount(line.values.reduce((sum, value) => sum + value, 0))}
                  </span>
                </li>
              ))}
            </ul>
            <ChartTrend
              label={`Challenges created and verified in ${range.phrase}`}
              description={`${formatCount(created)} created and ${formatCount(verified)} verified in ${range.phrase}. The busiest ${hourly ? "hour" : "day"} was ${bucketLabel(range, peak?.time, true)} with ${formatCount(peak?.challengesCreated ?? 0n)} created.`}
              labels={labels}
              series={series}
            />
            <wa-details className="mt-4 [--spacing:var(--wa-space-s)]" appearance="plain">
              <span slot="summary" className="text-sm font-medium">
                View as a table
              </span>
              <div className="max-h-80 overflow-y-auto">
                <Table label={`Challenges per ${hourly ? "hour" : "day"}`}>
                  <thead>
                    <tr>
                      <Th>{hourly ? "Hour" : "Day"}</Th>
                      <Th className="text-right">Created</Th>
                      <Th className="text-right">Verified by code</Th>
                      <Th className="text-right">Verified by link</Th>
                      <Th className="text-right">Out of attempts</Th>
                      <Th className="text-right">Blocked</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.points.map((point) => (
                      <Row key={String(point.time?.seconds)}>
                        <Td className="whitespace-nowrap">
                          {bucketLabel(range, point.time, true)}
                        </Td>
                        {[
                          point.challengesCreated,
                          point.verifiedByCode,
                          point.verifiedByLink,
                          point.challengesFailed,
                          point.challengesBlocked,
                        ].map((value, index) => (
                          <Td key={index} className="text-right tabular-nums">
                            {formatCount(value)}
                          </Td>
                        ))}
                      </Row>
                    ))}
                  </tbody>
                </Table>
              </div>
            </wa-details>
          </>
        )}
      </Section>

      <div className="grid gap-x-6 md:grid-cols-2">
        <Section title="How users verified" description="Verified challenges by credential.">
          {verified === 0 ? (
            <p className="text-sm text-quiet">No verified challenges in {range.phrase}.</p>
          ) : (
            <>
              <Breakdown bars={verifiedBars} />
              <ChartBars
                label="Verified challenges by credential"
                description={`${formatCount(byCode)} verified by code and ${formatCount(byLink)} by link in ${range.phrase}.`}
                bars={verifiedBars}
              />
            </>
          )}
        </Section>
        <Section
          title="Emails"
          description={
            capturing
              ? "Captured emails are never sent, so none bounce."
              : "Sent through your provider, and bounced back."
          }
        >
          {sent + bounced === 0 ? (
            <p className="text-sm text-quiet">No emails in {range.phrase}.</p>
          ) : (
            <>
              <Breakdown bars={emailBars} />
              <ChartBars
                label={capturing ? "Emails captured and bounced" : "Emails sent and bounced"}
                description={`${formatCount(sent)} ${capturing ? "captured" : "sent"} and ${formatCount(bounced)} bounced in ${range.phrase}.`}
                bars={emailBars}
              />
            </>
          )}
        </Section>
      </div>
    </>
  );
}
