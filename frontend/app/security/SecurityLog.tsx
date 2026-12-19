import { useInfiniteQuery } from "@connectrpc/connect-query";
import { faListTimeline } from "@fortawesome/sharp-regular-svg-icons/faListTimeline";
import { keepPreviousData } from "@tanstack/react-query";
import { useMemo, useState, type ReactNode } from "react";
import { lastSegment } from "~/api/names";
import { useInstance } from "~/dashboard/context";
import { plural } from "~/data/format";
import { LoadMore, byPageToken } from "~/data/paging";
import { useFilters } from "~/data/params";
import { DAY } from "~/data/range";
import { SecurityEventService } from "~/gen/emailauthn/admin/v1/security_event_service_pb";
import type { Event } from "~/gen/emailauthn/v1/event_pb";
import { NoMatch } from "~/ui/Filter";
import { EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { PAGE_DOCS } from "~/site";
import { EventDrawer } from "./EventDrawer";
import { SecurityEventTable } from "./EventTable";
import { ExportMenu } from "./Export";
import { EventFilters } from "./Filters";
import { advancedCount, clearedFilters, eventFilter, FILTER_KEYS, isFiltered } from "./filter";

const PAGE_SIZE = 100;

export function SecurityLog({
  title,
  description,
  parent,
  project,
  scope,
  projectLabel,
  lead,
  empty,
}: {
  title: string;
  description: string;
  parent: string;
  project?: string;
  scope: string;
  projectLabel?: (event: Event) => string;
  lead?: ReactNode;
  empty: string;
}) {
  const filters = useFilters();
  const get = filters.get;
  const query = FILTER_KEYS.map(get).join("\n");
  const filter = useMemo(() => eventFilter(get, project), [query, project]);
  const filtered = isFiltered(get);
  const [more, setMore] = useState(() => advancedCount(get) > 0);
  const opened = get("event");

  const events = useInfiniteQuery(
    SecurityEventService.method.listSecurityEvents,
    { parent, filter, pageSize: PAGE_SIZE, pageToken: "" },
    { ...byPageToken, placeholderData: keepPreviousData },
  );
  const retention = useInstance().data?.instance?.securityEventRetention;
  const kept = retention
    ? ` This instance keeps them for ${plural(Math.round((Number(retention.seconds) * 1000) / DAY), "day")}.`
    : "";
  const rows = events.data?.pages.flatMap((page) => page.events) ?? [];

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.security}
        title={title}
        description={`${description}${kept}`}
        actions={<ExportMenu parent={parent} filter={filter} scope={scope} />}
      />

      <Section flush>
        {lead}
        <EventFilters filters={filters} project={project} more={more} onMore={setMore} />
        <QueryView query={events} rows={6}>
          {() =>
            rows.length === 0 ? (
              filtered ? (
                <NoMatch title="No events match" onClear={() => filters.set(clearedFilters())}>
                  Nothing in this log fits these filters. Widen the time range or clear them.
                </NoMatch>
              ) : (
                <EmptyState icon={faListTimeline} title="No events yet">
                  {empty}
                </EmptyState>
              )
            ) : (
              <div className={`transition-opacity ${events.isPlaceholderData ? "opacity-60" : ""}`}>
                <SecurityEventTable
                  events={rows}
                  label="Security events"
                  project={projectLabel}
                  onOpen={(event) => filters.set({ event: lastSegment(event.name) })}
                />
                <LoadMore query={events} />
              </div>
            )
          }
        </QueryView>
      </Section>

      <EventDrawer
        id={opened}
        loaded={rows.find((event) => lastSegment(event.name) === opened)}
        usersPath={project ? "../users" : undefined}
        project={projectLabel}
        onNarrow={(changes) => {
          setMore(true);
          filters.set({ ...changes, event: "" });
        }}
        onClose={() => filters.set({ event: "" })}
      />
    </>
  );
}
