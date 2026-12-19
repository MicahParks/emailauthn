import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { License } from "~/gen/emailauthn/setup/v1/setup_pb";
import { CodeBlock } from "~/ui/CodeBlock";
import { CopyValue } from "~/ui/CopyValue";
import { Panel } from "../fields";
import { licenseTitle } from "../labels";
import { useSetup } from "../session";
import { StepForm } from "../Shell";
import { authorization } from "../token";

const SERVER_NAME = "emailauthn-setup";

export function AgentStep() {
  const { setup, answers } = useSetup();
  const uri = `${window.location.origin}/mcp`;
  const header = `Authorization: ${authorization()}`;
  const license =
    answers.license === License.COMMERCIAL
      ? "I chose the Commercial license: ask me for my license key."
      : `I chose the ${licenseTitle(setup, answers.license)} license.`;
  const prompt = `Set up EmailAuthn for production with the ${SERVER_NAME} MCP server. ${license} Ask me for each choice and each value you need, validate the draft, then write the files into ./emailauthn and tell me the next steps.`;
  return (
    <StepForm
      title="Hand setup to your agent"
      lede="Setup serves an MCP server for as long as it runs. Your agent asks you each question this page would, checks the draft against this version's settings, and writes the same files."
    >
      <Panel title="1. Connect your agent">
        <p className="text-pretty">In Claude Code, run this where your agent works:</p>
        <CodeBlock
          code={`claude mcp add --transport http ${SERVER_NAME} ${uri} --header "${header}"`}
          label="the command that adds the setup MCP server"
          wrap
        />
        <p className="text-pretty">
          In another agent, add a remote MCP server over HTTP at this URL, with this header. The
          header carries this run's token, which setup asks of every request: give it to your agent
          and to no one else.
        </p>
        <div className="flex flex-col items-start gap-1">
          <span className="text-sm font-medium">URL</span>
          <CopyValue value={uri} label="the MCP server's URL" wrap />
        </div>
        <div className="flex flex-col items-start gap-1">
          <span className="text-sm font-medium">Header</span>
          <CopyValue value={header} label="the header that carries the token" wrap />
        </div>
      </Panel>
      <Panel title="2. Ask it">
        <CodeBlock code={prompt} label="what to ask your agent" wrap />
        <p className="text-sm text-pretty text-quiet">
          Leave setup running until the agent has written the files. Each build generates new
          secrets, and the files the agent writes are the only copy.
        </p>
      </Panel>
      <wa-callout variant="warning">
        Through an agent, the secrets setup generates and the ones you give it, such as your email
        provider's API key, pass through the agent and its model provider. When they must not, go
        back and choose another path: this page builds the same files in your browser.
      </wa-callout>
    </StepForm>
  );
}
