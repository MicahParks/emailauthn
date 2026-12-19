import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import {
  callUnaryMethod,
  useInfiniteQuery,
  useQuery,
  useTransport,
} from "@connectrpc/connect-query";
import { faFileExport } from "@fortawesome/sharp-regular-svg-icons/faFileExport";
import { faUsers } from "@fortawesome/sharp-regular-svg-icons/faUsers";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { keepPreviousData } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router";
import { lastSegment } from "~/api/names";
import { useProject } from "~/dashboard/context";
import { formatCount, plural } from "~/data/format";
import { LoadMore, byPageToken } from "~/data/paging";
import { useFilters } from "~/data/params";
import { SignInPolicyService } from "~/gen/emailauthn/admin/v1/sign_in_policy_service_pb";
import { ExportFormat } from "~/gen/emailauthn/admin/v1/user_pb";
import { ProjectUserService } from "~/gen/emailauthn/admin/v1/user_service_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { usePagedExport } from "~/ui/Download";
import { FilterBar, FilterSearch, NoMatch } from "~/ui/Filter";
import { inputChecked } from "~/ui/form";
import { EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { UserStatus } from "~/ui/UserStatus";
import { PAGE_DOCS } from "~/site";

function OtherAddresses({ user, search }: { user: User; search: string }) {
  const others = user.emails.filter((email) => !email.primary);
  const needle = search.trim().toLowerCase();
  const matched = needle === "" ? [] : others.filter((email) => email.address.includes(needle));
  const rest = others.length - matched.length;
  if (others.length === 0) return null;
  return (
    <div className="max-w-80 text-xs wrap-break-word text-quiet">
      {matched.map((email) => (
        <div key={email.name}>{email.address}</div>
      ))}
      {rest > 0 && <div>+{plural(rest, "more address", "more addresses")}</div>}
    </div>
  );
}

export default function ProjectUsers() {
  const { project } = useProject();
  const navigate = useNavigate();
  const transport = useTransport();
  const filters = useFilters();
  const search = filters.get("email");
  const several = filters.get("addresses") === "several";
  const setSearch = (email: string) => filters.set({ email });
  const policy = useQuery(SignInPolicyService.method.getSignInPolicy, {
    name: `${project.name}/signInPolicy`,
  });
  const severalAllowed = policy.data?.signInPolicy?.oneEmailPerUser === false;

  const users = useInfiniteQuery(
    ProjectUserService.method.listProjectUsers,
    {
      parent: project.name,
      pageSize: 50,
      pageToken: "",
      emailContains: search,
      multipleEmails: several,
    },
    { ...byPageToken, placeholderData: keepPreviousData },
  );
  const exporting = usePagedExport();
  const exportUsers = () =>
    exporting.run(
      { name: "users.csv", type: "text/csv", done: "Users exported as CSV. The export is logged." },
      (pageToken) =>
        callUnaryMethod(transport, ProjectUserService.method.exportProjectUsers, {
          parent: project.name,
          format: ExportFormat.CSV,
          pageToken,
        }),
    );

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.users}
        title="Users"
        description="Everyone who has an account in this project. A user is one person, reached by any email address they have proved."
        actions={
          <wa-button
            appearance="outlined"
            loading={exporting.pending}
            onClick={() => void exportUsers()}
          >
            <FontAwesomeIcon slot="start" icon={faFileExport} />
            Export CSV
          </wa-button>
        }
      />

      <Section flush>
        <QueryView query={users} rows={5}>
          {(data) => {
            const rows = data.pages.flatMap((page) => page.users);
            if (rows.length === 0 && search === "" && !several) {
              return (
                <EmptyState
                  icon={faUsers}
                  title="No users yet"
                  action={
                    <wa-button appearance="outlined" onClick={() => navigate("..")}>
                      See how to start a sign-in
                    </wa-button>
                  }
                >
                  A user is created the first time someone signs in with a new address, or when your
                  backend calls CreateUser.
                </EmptyState>
              );
            }
            return (
              <>
                <FilterBar>
                  <FilterSearch
                    label="Email"
                    placeholder="Search by email"
                    value={search}
                    onChange={setSearch}
                  />
                  {(severalAllowed || several) && (
                    <wa-switch
                      size="s"
                      className="mb-1.5"
                      checked={several}
                      onChange={(event) =>
                        filters.set({ addresses: inputChecked(event) ? "several" : "" })
                      }
                    >
                      More than one address
                    </wa-switch>
                  )}
                </FilterBar>
                {rows.length === 0 ? (
                  <NoMatch
                    title="No users match"
                    clearLabel={several ? undefined : "Clear the search"}
                    onClear={filters.clear}
                  >
                    {several
                      ? `No user${search && ` matching “${search}”`} has more than one address.`
                      : `No email address in this project contains “${search}”.`}
                  </NoMatch>
                ) : (
                  <div
                    className={`transition-opacity ${users.isPlaceholderData ? "opacity-60" : ""}`}
                  >
                    <Table label="Users">
                      <thead>
                        <tr>
                          <Th>Email</Th>
                          <Th>Status</Th>
                          <Th className="text-right">Groups</Th>
                          <Th>Created</Th>
                          <Th>Last sign-in</Th>
                        </tr>
                      </thead>
                      <tbody>
                        {rows.map((row) => (
                          <Row key={row.name} onClick={() => navigate(lastSegment(row.name))}>
                            <Td>
                              <Link
                                to={lastSegment(row.name)}
                                className="block max-w-80 font-medium wrap-break-word hover:underline"
                                onClick={(click) => click.stopPropagation()}
                              >
                                {row.email}
                              </Link>
                              <OtherAddresses user={row} search={search} />
                              {row.externalId && (
                                <div className="font-mono text-xs text-quiet">{row.externalId}</div>
                              )}
                            </Td>
                            <Td>
                              <UserStatus user={row} />
                            </Td>
                            <Td className="text-right tabular-nums">
                              {formatCount(row.groups.length)}
                            </Td>
                            <Td>
                              <Time value={row.createTime} />
                            </Td>
                            <Td>
                              <Time value={row.lastSignInTime} fallback="Never" />
                            </Td>
                          </Row>
                        ))}
                      </tbody>
                    </Table>
                    <LoadMore query={users} />
                  </div>
                )}
              </>
            );
          }}
        </QueryView>
      </Section>
    </>
  );
}
