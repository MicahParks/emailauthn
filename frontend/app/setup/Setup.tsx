import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { Code, ConnectError } from "@connectrpc/connect";
import { useQuery } from "@connectrpc/connect-query";
import type { ReactNode } from "react";
import { isUnauthenticated } from "~/api/transport";
import { SetupService } from "~/gen/emailauthn/setup/v1/setup_service_pb";
import { CodeBlock } from "~/ui/CodeBlock";
import { Logo } from "~/ui/Logo";
import { Loading } from "~/ui/Query";
import type { StepId } from "./model";
import { SetupSession, useSetup } from "./session";
import { Shell } from "./Shell";
import { AdminStep } from "./steps/Admin";
import { AgentStep } from "./steps/Agent";
import { DatabaseStep } from "./steps/Database";
import { EmailStep } from "./steps/Email";
import { FilesStep } from "./steps/Files";
import { LicenseStep } from "./steps/License";
import { ModeStep } from "./steps/Mode";
import { PathStep } from "./steps/Path";
import { ReviewStep } from "./steps/Review";
import { SecurityStep } from "./steps/Security";
import { UrlStep } from "./steps/Url";
import { heldToken } from "./token";

const SETUP_COMMAND = "docker run --rm -p 127.0.0.1:8080:8080 micahparks/emailauthn setup";

const STEPS: Record<StepId, () => ReactNode> = {
  license: LicenseStep,
  mode: ModeStep,
  path: PathStep,
  agent: AgentStep,
  url: UrlStep,
  database: DatabaseStep,
  email: EmailStep,
  admin: AdminStep,
  security: SecurityStep,
  review: ReviewStep,
  files: FilesStep,
};

function Standalone({ children }: { children: ReactNode }) {
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center bg-lowered px-4 py-10">
      <span className="mb-8 text-xl">
        <Logo />
      </span>
      <div className="flex w-full max-w-xl flex-col gap-4 bg-raised p-6 shadow-hard-s line sm:p-8">
        {children}
      </div>
    </main>
  );
}

function notServed(error: unknown): boolean {
  return (
    error instanceof ConnectError &&
    (error.code === Code.Unimplemented || error.code === Code.NotFound)
  );
}

const WHERE =
  "Find it in the terminal where setup runs, under “Open this link to build your configuration”.";

function NeedsLink() {
  if (heldToken() === "") {
    return (
      <Standalone>
        <h1 className="text-2xl font-semibold">Open setup with its link</h1>
        <p className="text-pretty text-quiet">
          Setup answers only requests that carry this run's token, since what it is given can hold
          your secrets. The link it printed when it started carries the token.
        </p>
        <p className="text-pretty text-quiet">Open that link in this browser. {WHERE}</p>
      </Standalone>
    );
  }
  return (
    <Standalone>
      <h1 className="text-2xl font-semibold">Setup has a new link</h1>
      <p className="text-pretty text-quiet">
        Setup did not accept this page's token. It makes a new one each time it starts, so the link
        of an earlier run stops working.
      </p>
      <p className="text-pretty text-quiet">
        Open the link it printed this time, in this tab: the page keeps the answers you gave, and
        asks again only for the secrets you entered. {WHERE}
      </p>
    </Standalone>
  );
}

function CurrentStep() {
  const { step } = useSetup();
  const Step = STEPS[step];
  return <Step key={step} />;
}

export function Setup() {
  const query = useQuery(
    SetupService.method.getSetup,
    {},
    { staleTime: Infinity, refetchOnWindowFocus: false, refetchOnReconnect: false },
  );
  if (query.data) {
    return (
      <SetupSession setup={query.data}>
        <Shell>
          <CurrentStep />
        </Shell>
      </SetupSession>
    );
  }
  if (query.isPending) {
    return (
      <Standalone>
        <Loading rows={4} />
      </Standalone>
    );
  }
  if (isUnauthenticated(query.error)) return <NeedsLink />;
  if (notServed(query.error)) {
    return (
      <Standalone>
        <h1 className="text-2xl font-semibold">Setup is not running here</h1>
        <p className="text-pretty text-quiet">
          This is a running instance, and setup is its own command: it builds the files of a new
          instance, or loads an existing .env to change it, and serves this page while it runs.
        </p>
        <CodeBlock code={SETUP_COMMAND} label="the command that starts setup" wrap />
        <p className="text-pretty text-quiet">Then open the link it prints.</p>
      </Standalone>
    );
  }
  return (
    <Standalone>
      <h1 className="text-2xl font-semibold">Setup did not answer</h1>
      <p className="text-pretty text-quiet">
        This page could not reach it. If the setup command was stopped, start it again and open the
        link it prints: each run has its own.
      </p>
      <div>
        <wa-button appearance="outlined" onClick={() => void query.refetch()}>
          Try again
        </wa-button>
      </div>
    </Standalone>
  );
}
