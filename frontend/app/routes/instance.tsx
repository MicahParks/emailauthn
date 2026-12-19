import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useNavigate } from "react-router";
import { formatUtcDate, toDate } from "~/api/time";
import { BootstrapTokenWarning } from "~/dashboard/BootstrapToken";
import { useInstance, useInstanceAdmin, useInstanceUrls } from "~/dashboard/context";
import { InstanceAdminOnly } from "~/dashboard/InstanceAdminOnly";
import { EnvVar } from "~/dashboard/EnvVar";
import { LicensePanel } from "~/dashboard/License";
import { MCP_VARIABLE } from "~/dashboard/McpOff";
import { SYSTEM_EMAIL_PATH } from "~/dashboard/nav";
import type { Instance, McpStatus } from "~/gen/emailauthn/dashboard/v1/instance_pb";
import { Code } from "~/ui/Code";
import { CopyValue } from "~/ui/CopyValue";
import { Definition, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { PAGE_DOCS } from "~/site";

function McpServer({ mcp }: { mcp: McpStatus }) {
  const { mcpUri } = useInstanceUrls();
  return (
    <Section
      title="MCP server"
      description="Lets coding agents connect as a dashboard account, with that account's role, to set up and look into projects."
    >
      <dl className="divide-y divide-line">
        <Definition term="State">
          <wa-badge variant={mcp.enabled ? "success" : "neutral"} appearance="filled-outlined">
            {mcp.enabled ? "On" : "Off"}
          </wa-badge>
          {!mcp.enabled && (
            <p className="mt-1.5 text-quiet">
              /mcp and its OAuth endpoints answer 404, and connected agents cannot act. Their
              connections are kept for when it is back on.
            </p>
          )}
        </Definition>
        {mcp.enabled && (
          <Definition term="URL">
            <CopyValue value={mcpUri} label="MCP server URL" />
          </Definition>
        )}
        <Definition term="Set by">
          <EnvVar>{MCP_VARIABLE}</EnvVar>
          <p className="mt-1.5 text-quiet">
            {mcp.enabled ? (
              <>
                Unset it, or set it to <EnvVar>false</EnvVar>, to turn the MCP server off.
              </>
            ) : (
              <>
                Set it to <EnvVar>true</EnvVar> to turn the MCP server on.
              </>
            )}{" "}
            The server reads it when it starts, so a change takes effect at the next restart.
          </p>
        </Definition>
      </dl>
    </Section>
  );
}

function SystemEmail({ local }: { local: boolean }) {
  const navigate = useNavigate();
  return (
    <Section
      title="System email"
      description="The dashboard's own email: sign-in codes and invitations."
      actions={
        <wa-button size="s" appearance="outlined" onClick={() => navigate(SYSTEM_EMAIL_PATH)}>
          Open the log
        </wa-button>
      }
    >
      <p className="max-w-2xl text-sm text-pretty">
        {local ? (
          "In local mode none of it is sent. Each email is written to the server's log and kept whole in the system email log, with its code and link."
        ) : (
          <>
            The <EnvVar>EMAILAUTHN_SYSTEM_EMAIL_*</EnvVar> variables set how it is sent. The system
            email log lists each email and whether the provider accepted it, without its contents.
          </>
        )}
      </p>
    </Section>
  );
}

function Details({ instance }: { instance: Instance }) {
  const released = instance.license?.releaseTime;
  return (
    <>
      <BootstrapTokenWarning />
      <Section title="About">
        <dl className="divide-y divide-line">
          <Definition term="Version">
            <Code>{instance.version}</Code>
          </Definition>
          {released && <Definition term="Released">{formatUtcDate(toDate(released))}</Definition>}
          <Definition term="API URL">
            <CopyValue value={instance.apiUri} label="API URL" />
          </Definition>
          {instance.localMode && (
            <Definition term="Mode">
              Local: every email is logged, not sent.
              <p className="mt-1.5 text-quiet">
                <EnvVar>EMAILAUTHN_MODE=local</EnvVar> sets it. Leave it unset for an instance that
                sends email.
              </p>
            </Definition>
          )}
        </dl>
      </Section>
      <Section
        title="License"
        description="What this instance runs under, set by environment variables and verified offline."
      >
        <LicensePanel />
      </Section>
      <SystemEmail local={instance.localMode !== undefined} />
      {instance.mcp && <McpServer mcp={instance.mcp} />}
    </>
  );
}

export default function InstancePage() {
  const instance = useInstance();
  const admin = useInstanceAdmin();
  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.licenses}
        title="Instance"
        description="This EmailAuthn instance: what it runs, the license it runs under, its own email, and its MCP server."
      />
      {admin ? (
        <QueryView query={instance}>
          {(data) => data.instance && <Details instance={data.instance} />}
        </QueryView>
      ) : (
        <InstanceAdminOnly title="Only an instance admin can open this page">
          It shows the deployment's details: its version, license, system email, and MCP server. Ask
          the person who runs this instance.
        </InstanceAdminOnly>
      )}
    </>
  );
}
