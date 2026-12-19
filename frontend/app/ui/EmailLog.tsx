import "@awesome.me/webawesome-pro/dist/components/option/option.js";
import "@awesome.me/webawesome-pro/dist/components/select/select.js";
import { keepPreviousData } from "@tanstack/react-query";
import { useMemo, useRef, useState, type ReactNode } from "react";
import { lastSegment } from "~/api/names";
import { formatInstant } from "~/api/time";
import { LoadMore, byPageToken } from "~/data/paging";
import { listParam, selectedValues, useFilters } from "~/data/params";
import { EmailStatus } from "~/gen/emailauthn/admin/v1/email_message_pb";
import { providerLabel } from "~/settings/providers";
import { Dialog } from "./Dialog";
import { EMAIL_STATUSES, EmailStatusBadge, type LoggedEmail } from "./EmailStatus";
import { FilterBar, FilterSearch, NoMatch } from "./Filter";
import { Section } from "./Page";
import { QueryView } from "./Query";
import { Row, Table, Td, Th, ThActions } from "./Table";

type EmailList = {
  data: { pages: { emailMessages: LoggedEmail[] }[] } | undefined;
  error: unknown;
  isPending: boolean;
  isPlaceholderData: boolean;
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  refetch: () => unknown;
  fetchNextPage: () => unknown;
};

type EmailColumn = { heading: string; cell: (email: LoggedEmail) => ReactNode };

const providerColumn: EmailColumn = {
  heading: "Provider",
  cell: (email) => providerLabel(email.provider) || <span className="text-quiet">—</span>,
};

type EmailLogProps = {
  emails: EmailList;
  Preview: (props: { name: string }) => ReactNode;
  empty: ReactNode;
};

export const emailListOptions = { ...byPageToken, placeholderData: keepPreviousData };

export function useEmailListInput(whole: boolean) {
  const filters = useFilters();
  const toContains = filters.get("to");
  const status = whole ? "" : filters.get("status");
  const statuses = useMemo(() => listParam(status).map(Number), [status]);
  return { pageSize: 50, pageToken: "", toContains, statuses };
}

function NoEmailMatches({ onClear }: { onClear: () => void }) {
  return (
    <NoMatch title="No emails match" onClear={onClear}>
      No email fits these filters.
    </NoMatch>
  );
}

function EmailTable({ emails, Preview, empty, column }: EmailLogProps & { column: EmailColumn }) {
  const [viewing, setViewing] = useState("");
  const filters = useFilters();
  const to = filters.get("to");
  const status = filters.get("status");

  return (
    <>
      <Section flush>
        <FilterBar>
          <FilterSearch
            label="Recipient"
            placeholder="Contains"
            value={to}
            onChange={(value) => filters.set({ to: value })}
          />
          <wa-select
            className="min-w-0 flex-1 basis-56"
            size="s"
            label="Status"
            placeholder="Any status"
            multiple
            with-clear
            max-options-visible={2}
            value={listParam(status)}
            onChange={(event) => filters.set({ status: selectedValues(event) })}
          >
            {EMAIL_STATUSES.map((option) => (
              <wa-option key={option.status} value={String(option.status)}>
                {option.label}
              </wa-option>
            ))}
          </wa-select>
        </FilterBar>
        <QueryView query={emails} rows={6}>
          {(data) => {
            const rows = data.pages.flatMap((page) => page.emailMessages);
            if (rows.length === 0) {
              return to !== "" || status !== "" ? (
                <NoEmailMatches onClear={filters.clear} />
              ) : (
                empty
              );
            }
            return (
              <div className={`transition-opacity ${emails.isPlaceholderData ? "opacity-60" : ""}`}>
                <Table label="Emails">
                  <thead>
                    <tr>
                      <Th>To</Th>
                      <Th>Subject</Th>
                      <Th>Status</Th>
                      <Th>{column.heading}</Th>
                      <Th>Sent</Th>
                      <ThActions />
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row) => {
                      const known = EMAIL_STATUSES.find((option) => option.status === row.status);
                      const explanation =
                        row.statusDetail ||
                        (known && known.tone !== "neutral" && known.tone !== "success"
                          ? known.meaning
                          : "");
                      return (
                        <Row key={row.name}>
                          <Td className="font-medium">
                            <span className="block max-w-72 wrap-break-word">{row.to}</span>
                          </Td>
                          <Td className="min-w-40">{row.subject}</Td>
                          <Td className="min-w-48">
                            <EmailStatusBadge status={row.status} />
                            {explanation && (
                              <div className="mt-1 max-w-xs text-xs text-quiet">{explanation}</div>
                            )}
                          </Td>
                          <Td className="whitespace-nowrap">{column.cell(row)}</Td>
                          <Td className="whitespace-nowrap text-quiet tabular-nums">
                            {formatInstant(row.createTime)}
                          </Td>
                          <Td className="text-right">
                            {row.status === EmailStatus.CAPTURED && (
                              <wa-button
                                size="s"
                                appearance="outlined"
                                onClick={() => setViewing(row.name)}
                              >
                                View
                              </wa-button>
                            )}
                          </Td>
                        </Row>
                      );
                    })}
                  </tbody>
                </Table>
                <LoadMore query={emails} />
              </div>
            );
          }}
        </QueryView>
      </Section>

      <Dialog label="Captured email" open={viewing !== ""} wide onClose={() => setViewing("")}>
        {viewing && <Preview name={viewing} />}
      </Dialog>
    </>
  );
}

function EmailReader({ emails, Preview, empty }: EmailLogProps) {
  const preview = useRef<HTMLDivElement>(null);
  const filters = useFilters();
  const to = filters.get("to");
  const chosen = filters.get("message");

  return (
    <Section flush>
      <QueryView query={emails} rows={6}>
        {(data) => {
          const rows = data.pages.flatMap((page) => page.emailMessages);
          if (rows.length === 0 && to === "") return empty;
          const first = rows[0]?.name ?? "";
          const open = chosen || lastSegment(first);
          return (
            <div className="grid xl:grid-cols-[21rem_minmax(0,1fr)]">
              <div className="min-w-0 line-b xl:border-r xl:border-b-0">
                <FilterBar>
                  <FilterSearch
                    label="Recipient"
                    placeholder="Contains"
                    value={to}
                    onChange={(value) => filters.set({ to: value })}
                  />
                </FilterBar>
                {rows.length === 0 ? (
                  <NoEmailMatches onClear={() => filters.set({ to: "" })} />
                ) : (
                  <ul
                    aria-label="Captured emails"
                    className="max-h-80 divide-y divide-line overflow-y-auto line-t xl:max-h-208"
                  >
                    {rows.map((row) => {
                      const id = lastSegment(row.name);
                      return (
                        <li key={row.name}>
                          <button
                            type="button"
                            aria-current={id === open}
                            className="group block w-full px-5 py-3 text-left hover:bg-lowered aria-[current=true]:bg-brand-quiet aria-[current=true]:text-brand-text"
                            onClick={(event) => {
                              filters.set({ message: id });
                              const top = preview.current?.getBoundingClientRect().top ?? 0;
                              if (top >= event.currentTarget.getBoundingClientRect().bottom) {
                                preview.current?.scrollIntoView({ block: "nearest" });
                              }
                            }}
                          >
                            <span className="block truncate text-sm font-medium">{row.to}</span>
                            <span className="block truncate text-sm">{row.subject}</span>
                            <span className="block text-xs text-quiet group-aria-[current=true]:text-brand-text">
                              {formatInstant(row.createTime)}
                            </span>
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                )}
                <LoadMore query={emails} />
              </div>
              <div ref={preview} className="min-w-0 scroll-mt-20">
                {first && <Preview name={`${first.slice(0, -lastSegment(first).length)}${open}`} />}
              </div>
            </div>
          );
        }}
      </QueryView>
    </Section>
  );
}

export function EmailLog({
  whole,
  column = providerColumn,
  ...log
}: EmailLogProps & { whole: boolean; column?: EmailColumn }) {
  return whole ? <EmailReader {...log} /> : <EmailTable {...log} column={column} />;
}
