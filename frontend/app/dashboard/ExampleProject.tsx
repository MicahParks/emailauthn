import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { callUnaryMethod, useTransport } from "@connectrpc/connect-query";
import { faArrowRight } from "@fortawesome/sharp-regular-svg-icons/faArrowRight";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { faFlask } from "@fortawesome/sharp-regular-svg-icons/faFlask";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useMutation } from "@tanstack/react-query";
import { useRef } from "react";
import { Link } from "react-router";
import { lastSegment } from "~/api/names";
import { ApiKeyKind } from "~/gen/emailauthn/admin/v1/api_key_pb";
import { ApiKeyService } from "~/gen/emailauthn/admin/v1/api_key_service_pb";
import { ProjectService } from "~/gen/emailauthn/dashboard/v1/project_service_pb";
import { signInCommand } from "~/site";
import { CodeBlock } from "~/ui/CodeBlock";
import { CopyValue } from "~/ui/CopyValue";
import { Failure } from "~/ui/Failure";
import { Definition } from "~/ui/Page";
import { ShownOnce } from "~/ui/SecretReveal";
import { useInstanceUrls, useRefresh } from "./context";
import { projectEmailsPath, projectPath } from "./nav";

export const EXAMPLE_PROJECT = "Example";
const EXAMPLE_EMAIL = "user@example.com";

type Example = { project: string; secretKey: string; publishableKey: string };

export function useExampleProject() {
  const transport = useTransport();
  const refresh = useRefresh();
  const made = useRef<Partial<Example>>({});
  return useMutation({
    mutationFn: async (): Promise<Example> => {
      const key = async (kind: ApiKeyKind) => {
        const created = await callUnaryMethod(transport, ApiKeyService.method.createApiKey, {
          parent: made.current.project,
          apiKey: { displayName: EXAMPLE_PROJECT, kind },
        });
        return created.apiKey?.secret ?? "";
      };
      if (!made.current.project) {
        const created = await callUnaryMethod(transport, ProjectService.method.createProject, {
          project: { displayName: EXAMPLE_PROJECT },
        });
        made.current.project = created.project?.name ?? "";
      }
      made.current.secretKey ??= await key(ApiKeyKind.SECRET);
      made.current.publishableKey ??= await key(ApiKeyKind.PUBLISHABLE);
      return made.current as Example;
    },
    onSettled: refresh,
  });
}

type ExampleMutation = ReturnType<typeof useExampleProject>;

function Offer({ example }: { example: ExampleMutation }) {
  return (
    <div className="flex h-full flex-col justify-between gap-6 bg-raised p-5 shadow-hard-s line">
      <div className="min-w-0">
        <h2 className="flex items-center gap-2 font-semibold">
          <FontAwesomeIcon icon={faFlask} className="size-4 text-quiet" />
          Example project
        </h2>
        <p className="mt-1 text-sm text-pretty text-quiet">
          One click creates a project named {EXAMPLE_PROJECT} with a secret key and a publishable
          key, and a request to run against it.
        </p>
        <Failure error={example.error} className="mt-3" />
      </div>
      <div>
        <wa-button
          size="s"
          appearance="outlined"
          loading={example.isPending}
          onClick={() => example.mutate()}
        >
          {example.error ? "Try again" : "Create the Example project"}
        </wa-button>
      </div>
    </div>
  );
}

function Created({ example }: { example: Example }) {
  const { apiUri } = useInstanceUrls();
  const project = lastSegment(example.project);
  return (
    <div className="bg-raised p-5 shadow-hard-s line">
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <h2 className="flex items-center gap-2 font-semibold">
          <FontAwesomeIcon icon={faCircleCheck} className="size-4 text-success-text" />
          Example project created
        </h2>
        <Link
          to={projectPath(project)}
          className="group flex items-center gap-2 text-sm font-medium text-brand-text"
        >
          Open the project
          <FontAwesomeIcon
            icon={faArrowRight}
            className="size-3 transition-transform group-hover:translate-x-0.5"
          />
        </Link>
      </div>
      <dl className="mt-2 divide-y divide-line">
        <Definition term="Secret key">
          <div className="flex max-w-2xl flex-col items-start gap-2">
            <ShownOnce secret={example.secretKey} label="secret key" />
          </div>
        </Definition>
        <Definition term="Publishable key">
          <CopyValue value={example.publishableKey} label="publishable key" wrap />
        </Definition>
      </dl>
      <h3 className="mb-2 pt-4 text-sm font-semibold line-t">Try it</h3>
      <CodeBlock
        code={signInCommand(apiUri, example.secretKey, EXAMPLE_EMAIL)}
        label="curl command"
      />
      <p className="mt-2 max-w-2xl text-sm text-pretty text-quiet">
        Run it in a terminal. It starts a sign-in flow for {EXAMPLE_EMAIL}, and no email is sent:
        the email is written to the server's log and kept in the project's{" "}
        <Link to={projectEmailsPath(project)} className="font-medium text-brand-text underline">
          email log
        </Link>
        , with its code.
      </p>
    </div>
  );
}

export function ExampleProject({ example }: { example: ExampleMutation }) {
  return example.data ? (
    <li className="col-span-full min-w-0">
      <Created example={example.data} />
    </li>
  ) : (
    <li className="min-w-0">
      <Offer example={example} />
    </li>
  );
}
