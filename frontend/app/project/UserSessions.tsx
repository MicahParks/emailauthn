import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useInfiniteQuery, useMutation } from "@connectrpc/connect-query";
import { faLaptopMobile } from "@fortawesome/sharp-regular-svg-icons/faLaptopMobile";
import { useState } from "react";
import { isPast } from "~/api/time";
import { useProject, useRefresh } from "~/dashboard/context";
import { describeAgent, plural } from "~/data/format";
import { LoadMore, byPageToken } from "~/data/paging";
import { ProjectUserService } from "~/gen/emailauthn/admin/v1/user_service_pb";
import type { Session } from "~/gen/emailauthn/v1/session_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { Confirm } from "~/ui/Confirm";
import { inputChecked } from "~/ui/form";
import { EmptyState, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

function sessionState(session: Session | undefined): { label: string; active: boolean } {
  if (session?.revokeTime) return { label: "Revoked", active: false };
  if (isPast(session?.expireTime)) return { label: "Expired", active: false };
  return { label: "Active", active: true };
}

export function UserSessions({ user }: { user: User }) {
  const { canDevelop } = useProject();
  const refresh = useRefresh();
  const [showInactive, setShowInactive] = useState(false);
  const [revoking, setRevoking] = useState<Session | null>(null);
  const [revokingAll, setRevokingAll] = useState(false);
  const sessions = useInfiniteQuery(
    ProjectUserService.method.listProjectUserSessions,
    { parent: user.name, pageSize: 50, pageToken: "", showInactive },
    byPageToken,
  );
  const revoke = useMutation(ProjectUserService.method.revokeProjectUserSessions, {
    onSuccess: async (response, variables) => {
      await refresh();
      setRevoking(null);
      setRevokingAll(false);
      toast.success(
        variables.name === user.name
          ? `${plural(response.revokedCount, "session")} revoked.`
          : "Session revoked.",
      );
    },
    onError: (error) => toast.error(error),
  });
  const rows = sessions.data?.pages.flatMap((page) => page.sessions) ?? [];
  const anyActive = rows.some((row) => sessionState(row).active) || sessions.hasNextPage;

  return (
    <Section
      title="Sessions"
      description="Each is this user signed in on one device."
      flush
      actions={
        <>
          <wa-switch
            size="s"
            checked={showInactive}
            onChange={(event) => setShowInactive(inputChecked(event))}
          >
            Show ended
          </wa-switch>
          {canDevelop && anyActive && (
            <wa-button
              size="s"
              appearance="outlined"
              variant="danger"
              onClick={() => setRevokingAll(true)}
            >
              Revoke all
            </wa-button>
          )}
        </>
      }
    >
      <QueryView query={sessions}>
        {() =>
          rows.length === 0 ? (
            <EmptyState
              icon={faLaptopMobile}
              title={showInactive ? "No sessions" : "No active sessions"}
            >
              A session starts when this user signs in, and lasts until it expires or is revoked.
            </EmptyState>
          ) : (
            <>
              <Table label="Sessions">
                <thead>
                  <tr>
                    <Th>Created</Th>
                    <Th>Last refreshed</Th>
                    <Th>Expires</Th>
                    <Th>IP address</Th>
                    <Th>User agent</Th>
                    <Th>State</Th>
                    <ThActions />
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => {
                    const state = sessionState(row);
                    const agent = row.userAgent;
                    return (
                      <Row key={row.name}>
                        <Td>
                          <Time value={row.createTime} />
                        </Td>
                        <Td>
                          <Time value={row.lastRefreshTime} fallback="Never" />
                        </Td>
                        <Td>
                          <Time value={row.expireTime} />
                        </Td>
                        <Td className="font-mono text-[0.8125rem] whitespace-nowrap">
                          {row.ipAddress || <span className="font-sans text-quiet">Unknown</span>}
                        </Td>
                        <Td className="min-w-44">
                          {agent ? (
                            <span title={agent}>{describeAgent(agent)}</span>
                          ) : (
                            <span className="text-quiet">Unknown</span>
                          )}
                        </Td>
                        <Td>
                          <wa-badge
                            variant={state.active ? "success" : "neutral"}
                            appearance={state.active ? "filled" : "outlined"}
                          >
                            {state.label}
                          </wa-badge>
                        </Td>
                        <Td className="text-right">
                          {canDevelop && state.active && (
                            <wa-button
                              size="s"
                              appearance="outlined"
                              variant="danger"
                              onClick={() => setRevoking(row)}
                            >
                              Revoke
                            </wa-button>
                          )}
                        </Td>
                      </Row>
                    );
                  })}
                </tbody>
              </Table>
              <LoadMore query={sessions} />
            </>
          )
        }
      </QueryView>

      <Confirm
        open={revoking !== null}
        title="Revoke this session?"
        confirmLabel="Revoke session"
        danger
        pending={revoke.isPending}
        onConfirm={() => revoking && revoke.mutate({ name: revoking.name })}
        onClose={() => setRevoking(null)}
      >
        The session ends now and its refresh token stops working. An access token it already holds
        still passes local verification until it expires.
      </Confirm>
      <Confirm
        open={revokingAll}
        title="Revoke all sessions?"
        confirmLabel="Revoke all sessions"
        danger
        pending={revoke.isPending}
        onConfirm={() => revoke.mutate({ name: user.name })}
        onClose={() => setRevokingAll(false)}
      >
        <strong className="font-medium">{user.email}</strong> is signed out everywhere: every active
        session ends now. They can sign in again.
      </Confirm>
    </Section>
  );
}
