import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useQuery } from "@connectrpc/connect-query";
import { faBookOpen } from "@fortawesome/sharp-regular-svg-icons/faBookOpen";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { Link } from "react-router";
import { isPast } from "~/api/time";
import {
  useEmailFate,
  useInstanceUrls,
  useMcp,
  useProject,
  type EmailFate,
} from "~/dashboard/context";
import { ACCOUNT_PATH } from "~/dashboard/nav";
import { McpOff } from "~/dashboard/McpOff";
import { ApiKeyKind, type ApiKey } from "~/gen/emailauthn/admin/v1/api_key_pb";
import { ApiKeyService } from "~/gen/emailauthn/admin/v1/api_key_service_pb";
import type { Project } from "~/gen/emailauthn/admin/v1/project_pb";
import { DOCS_BUILD_WITH_AI_PATH, skillInstallCommand } from "~/site";
import { CodeBlock } from "~/ui/CodeBlock";
import { CopyValue } from "~/ui/CopyValue";
import { Definition, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";

function publishable(keys: ApiKey[]): string | undefined {
  return keys.find(
    (key) => key.kind === ApiKeyKind.PUBLISHABLE && !key.revokeTime && !isPast(key.expireTime),
  )?.secret;
}

const emails: Record<EmailFate, string> = {
  logged:
    "The instance runs in local mode, so its emails are kept in the dashboard's email log and written to the server's log, and never sent.",
  captured:
    "It has no email provider, so its emails are captured in the dashboard's email log and never sent.",
  sent: "It sends real email through its provider.",
};

function starterPrompt(project: Project, fate: EmailFate, apiUri: string, key?: string) {
  const createsKeys = fate !== "sent";
  const lines = [
    "Add email sign-in to this app with EmailAuthn. Read the EmailAuthn skill before you write code.",
    "",
    `- Project: ${project.name} (${project.displayName}). ${emails[fate]}`,
    `- API base URL: ${apiUri}`,
  ];
  if (key) {
    lines.push(`- Publishable key: ${key}`);
  } else if (createsKeys) {
    lines.push(
      "- Publishable key: none yet. If the app signs in from a browser or a mobile app, create one with create_api_key.",
    );
  } else {
    lines.push(
      "- Publishable key: none yet. If the app signs in from a browser or a mobile app, ask me for one.",
    );
  }
  lines.push(
    "",
    createsKeys
      ? "Use the EmailAuthn MCP server: create a secret key for the backend with create_api_key and keep it on the server, out of the repository. To finish a sign-in, read the captured email with list_emails and get_email."
      : "Use the EmailAuthn MCP server to read the project's settings and events. Ask me for a secret key for the backend, and keep it on the server, out of the repository.",
  );
  return lines.join("\n");
}

export function AgentSetup() {
  const mcp = useMcp();
  if (!mcp.enabled) {
    return mcp.admin ? (
      <Section
        title="Set up a coding agent"
        description="Agents connect to this instance through its MCP server."
      >
        <McpOff />
      </Section>
    ) : null;
  }
  return <AgentPanel />;
}

function AgentPanel() {
  const { project } = useProject();
  const fate = useEmailFate(project);
  const { apiUri, mcpUri } = useInstanceUrls();
  const keys = useQuery(ApiKeyService.method.listApiKeys, {
    parent: project.name,
    showRevoked: false,
  });

  return (
    <Section
      title="Set up a coding agent"
      description="Give an agent the EmailAuthn skill and this instance's MCP server, then start it with the prompt. Connected, it acts as you, with your role."
      actions={
        <wa-button
          size="s"
          appearance="outlined"
          href={DOCS_BUILD_WITH_AI_PATH}
          target="_blank"
          rel="noopener"
        >
          <FontAwesomeIcon slot="start" icon={faBookOpen} />
          Build with AI
        </wa-button>
      }
    >
      <dl className="divide-y divide-line">
        <Definition term="Skill">
          <CopyValue
            value={skillInstallCommand(window.location.origin)}
            label="skill install command"
            wrap
          />
          <p className="mt-1.5 text-quiet">Run it in your app's directory. It needs Node.js.</p>
        </Definition>
        <Definition term="MCP server">
          <CopyValue value={mcpUri} label="MCP server URL" wrap />
          <p className="mt-1.5 text-quiet">
            Add it to the agent as a remote server. The agent opens this dashboard for you to allow
            it, and your{" "}
            <Link to={ACCOUNT_PATH} className="font-medium text-brand-text underline">
              account
            </Link>{" "}
            lists the agents you connected.
          </p>
        </Definition>
        <Definition term="Starter prompt">
          <QueryView query={keys} rows={3}>
            {(data) => {
              const key = publishable(data.apiKeys);
              return (
                <>
                  <CodeBlock
                    code={starterPrompt(project, fate, apiUri, key)}
                    label="starter prompt"
                    wrap
                  />
                  {!key && (
                    <p className="mt-1.5 text-quiet">
                      This project has no publishable key yet.{" "}
                      <Link to="keys" className="font-medium text-brand-text underline">
                        Create one
                      </Link>{" "}
                      and it appears in the prompt.
                    </p>
                  )}
                </>
              );
            }}
          </QueryView>
        </Definition>
      </dl>
    </Section>
  );
}
