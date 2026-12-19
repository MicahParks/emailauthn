import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { faPlug } from "@fortawesome/sharp-regular-svg-icons/faPlug";
import { useState } from "react";
import { hostOf } from "~/data/format";
import { ConnectionScope, type Connection } from "~/gen/emailauthn/dashboard/v1/connection_pb";
import { ConnectionService } from "~/gen/emailauthn/dashboard/v1/connection_service_pb";
import { Confirm } from "~/ui/Confirm";
import { CopyValue } from "~/ui/CopyValue";
import { EmptyState, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th, ThActions } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";
import { useInstanceUrls, useMcp, useRefresh } from "./context";
import { TurnOnMcp } from "./McpOff";

export function Connections() {
  const refresh = useRefresh();
  const { mcpUri } = useInstanceUrls();
  const mcp = useMcp();
  const [disconnecting, setDisconnecting] = useState<Connection | null>(null);
  const connections = useQuery(ConnectionService.method.listConnections, {});
  const disconnect = useMutation(ConnectionService.method.deleteConnection, {
    onSuccess: async () => {
      await refresh();
      setDisconnecting(null);
      toast.success("Disconnected. Its tokens stopped working immediately.");
    },
    onError: (error) => toast.error(error),
  });

  if (!mcp.enabled && !mcp.admin && connections.data?.connections.length === 0) return null;
  return (
    <Section
      title="Connections"
      description={
        mcp.enabled ? (
          "Agents you allowed to act as you through this instance's MCP server. Each one has your role in every project, and what it changes is recorded in the security log under your name."
        ) : (
          <>
            Agents you allowed to act as you through this instance's MCP server. It is off, so they
            cannot act until it is back on; their connections are kept.
            {mcp.admin && (
              <>
                {" "}
                <TurnOnMcp /> to turn it on.
              </>
            )}
          </>
        )
      }
      flush
    >
      <QueryView query={connections} rows={2}>
        {(data) =>
          data.connections.length === 0 && !mcp.enabled ? (
            <EmptyState icon={faPlug} title="The MCP server is off">
              No agent can connect until it is turned on.
            </EmptyState>
          ) : data.connections.length === 0 ? (
            <EmptyState icon={faPlug} title="No agents connected">
              Add this server to an agent that speaks MCP, such as Claude Code or Cursor. It opens
              this dashboard and asks you to allow it.
              <span className="mt-3 block">
                <CopyValue value={mcpUri} label="MCP server URL" />
              </span>
            </EmptyState>
          ) : (
            <Table label="Connections">
              <thead>
                <tr>
                  <Th>Agent</Th>
                  <Th>Access</Th>
                  <Th>Connected</Th>
                  <Th>Last used</Th>
                  <ThActions />
                </tr>
              </thead>
              <tbody>
                {data.connections.map((connection) => (
                  <Row key={connection.name}>
                    <Td>
                      <div className="font-medium">{connection.clientName}</div>
                      <div className="font-mono text-xs text-quiet">
                        {hostOf(connection.clientId)}
                      </div>
                    </Td>
                    <Td>
                      <wa-badge
                        variant={
                          connection.scopes.includes(ConnectionScope.WRITE) ? "warning" : "neutral"
                        }
                        appearance="filled"
                      >
                        {connection.scopes.includes(ConnectionScope.WRITE)
                          ? "Read and change"
                          : "Read"}
                      </wa-badge>
                    </Td>
                    <Td>
                      <Time value={connection.createTime} />
                    </Td>
                    <Td>
                      <Time value={connection.lastUseTime} fallback="Never" />
                    </Td>
                    <Td className="text-right">
                      <wa-button
                        size="s"
                        appearance="outlined"
                        variant="danger"
                        onClick={() => setDisconnecting(connection)}
                      >
                        Disconnect
                      </wa-button>
                    </Td>
                  </Row>
                ))}
              </tbody>
            </Table>
          )
        }
      </QueryView>

      <Confirm
        open={disconnecting !== null}
        title={`Disconnect ${disconnecting?.clientName ?? "this agent"}?`}
        confirmLabel="Disconnect"
        danger
        pending={disconnect.isPending}
        onConfirm={() => disconnecting && disconnect.mutate({ name: disconnecting.name })}
        onClose={() => setDisconnecting(null)}
      >
        Its tokens stop working at once. To use it again, connect it from the agent and allow it
        here.
      </Confirm>
    </Section>
  );
}
