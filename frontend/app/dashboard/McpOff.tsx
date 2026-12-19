import { EnvVar } from "./EnvVar";

export const MCP_VARIABLE = "EMAILAUTHN_MCP_ENABLED";

export function TurnOnMcp() {
  return (
    <>
      Set <EnvVar>{MCP_VARIABLE}=true</EnvVar> and restart the server
    </>
  );
}

export function McpOff() {
  return (
    <p className="text-sm text-pretty text-quiet">
      This instance's MCP server is off. <TurnOnMcp /> so a coding agent can connect as you.
    </p>
  );
}
