import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/card/card.js";
import "@awesome.me/webawesome-pro/dist/components/checkbox/checkbox.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { useState } from "react";
import { Link, useLocation, useSearchParams } from "react-router";
import { isUnanswerable } from "~/api/transport";
import { useAccount } from "~/dashboard/context";
import { ACCOUNT_PATH } from "~/dashboard/nav";
import { LocalModeBanner } from "~/dashboard/LocalMode";
import { isStaleSignIn, SignInAgainButton, SignInFailure } from "~/dashboard/SignInAgain";
import { hostOf } from "~/data/format";
import { ConnectionScope, type Authorization } from "~/gen/emailauthn/dashboard/v1/connection_pb";
import { ConnectionService } from "~/gen/emailauthn/dashboard/v1/connection_service_pb";
import { Failure } from "~/ui/Failure";
import { inputChecked } from "~/ui/form";
import { Logo } from "~/ui/Logo";
import { SchemeToggle } from "~/ui/SchemeToggle";
import { Failed, Loading } from "~/ui/Query";

export function meta() {
  return [{ title: "Connect an agent — EmailAuthn" }];
}

function isLoopback(uri: string): boolean {
  try {
    const { hostname } = new URL(uri);
    return (
      hostname === "localhost" ||
      hostname === "127.0.0.1" ||
      hostname === "[::1]" ||
      hostname.endsWith(".localhost")
    );
  } catch {
    return false;
  }
}

function Consent({ authorization, email }: { authorization: Authorization; email: string }) {
  const offersWrite = authorization.scopes.includes(ConnectionScope.WRITE);
  const [write, setWrite] = useState(false);
  const leave = (response: { redirectUri: string }) => window.location.assign(response.redirectUri);
  const approve = useMutation(ConnectionService.method.approveAuthorization, { onSuccess: leave });
  const deny = useMutation(ConnectionService.method.denyAuthorization, { onSuccess: leave });
  const busy = approve.isPending || deny.isPending || approve.isSuccess || deny.isSuccess;
  const stale = isStaleSignIn(approve.error) && !deny.error;
  const location = useLocation();
  const name = authorization.clientName;

  return (
    <div className="flex flex-col gap-5">
      <div>
        <h1 className="text-xl font-semibold text-balance">Connect {name}</h1>
        <p className="mt-1 text-sm text-pretty text-quiet">
          {name}, published at{" "}
          <span className="font-mono text-[0.8125rem] break-all text-body">
            {hostOf(authorization.clientId)}
          </span>
          , wants to act as <strong className="font-medium break-all text-body">{email}</strong> in
          this dashboard, with your role in each project.
        </p>
      </div>

      <div className="flex flex-col gap-3">
        <wa-checkbox
          checked
          disabled
          hint="Projects, users, sessions, events, emails, and webhooks."
        >
          Read
        </wa-checkbox>
        {offersWrite && (
          <wa-checkbox
            checked={write}
            hint="Create API keys for a project that captures its email, run the domain check, and send test emails."
            onChange={(event) => setWrite(inputChecked(event))}
          >
            Make changes
          </wa-checkbox>
        )}
      </div>

      <div>
        <h2 className="text-sm font-medium">It will return to</h2>
        <p className="mt-1 well px-3 py-2 font-mono text-[0.8125rem] break-all">
          {authorization.redirectUri}
        </p>
      </div>

      {isLoopback(authorization.redirectUri) && (
        <wa-callout variant="warning" size="s">
          That address is a program on this computer, and any program can claim to be {name}. Allow
          it only if you started this from {name} yourself, a moment ago.
        </wa-callout>
      )}
      {stale ? (
        <>
          <SignInFailure error={approve.error} action={`${name} is connected`} />
          <p className="text-sm text-pretty text-quiet">
            Signing in brings you back to this request, which stays open for ten minutes from when{" "}
            {name} made it.
          </p>
        </>
      ) : (
        <Failure error={deny.error ?? approve.error} />
      )}

      <div className="flex flex-wrap justify-end gap-2">
        <wa-button
          appearance="outlined"
          disabled={busy}
          loading={deny.isPending}
          onClick={() => deny.mutate({ name: authorization.name })}
        >
          Deny
        </wa-button>
        {stale ? (
          <SignInAgainButton next={location.pathname + location.search} footer={false} />
        ) : (
          <wa-button
            variant="brand"
            disabled={busy}
            loading={approve.isPending}
            onClick={() =>
              approve.mutate({
                name: authorization.name,
                scopes: write
                  ? [ConnectionScope.READ, ConnectionScope.WRITE]
                  : [ConnectionScope.READ],
              })
            }
          >
            Allow
          </wa-button>
        )}
      </div>
    </div>
  );
}

function Expired() {
  return (
    <div className="flex flex-col gap-3">
      <h1 className="text-xl font-semibold text-balance">Nothing to connect</h1>
      <p className="text-sm text-pretty text-quiet">
        This request to connect an agent has expired or was already answered. Start again from the
        agent: it opens a new request, good for ten minutes.
      </p>
      <p className="text-sm">
        <Link to={ACCOUNT_PATH} className="font-medium text-brand-text underline">
          See your connections
        </Link>
      </p>
    </div>
  );
}

export default function Connect() {
  const [params] = useSearchParams();
  const request = params.get("request") ?? "";
  const account = useAccount();
  const authorization = useQuery(
    ConnectionService.method.getAuthorization,
    { name: `authorizations/${request}` },
    { enabled: request !== "", retry: false, refetchOnWindowFocus: false },
  );
  const found = authorization.data?.authorization;

  let body;
  if (found) body = <Consent authorization={found} email={account.data?.account?.email ?? ""} />;
  else if (request === "" || isUnanswerable(authorization.error)) body = <Expired />;
  else if (authorization.isPending) body = <Loading rows={4} />;
  else
    body = (
      <>
        <h1 className="text-xl font-semibold text-balance">Connect an agent</h1>
        <Failed error={authorization.error} retry={authorization.refetch} />
      </>
    );

  return (
    <div className="flex min-h-dvh flex-col bg-lowered">
      <LocalModeBanner />
      <main className="relative flex flex-1 flex-col items-center justify-center px-4 py-10">
        <SchemeToggle className="absolute top-4 right-4" />
        <Link to="/dashboard" className="mb-8 text-xl" aria-label="EmailAuthn dashboard">
          <Logo />
        </Link>
        <wa-card className="w-full max-w-md">{body}</wa-card>
      </main>
    </div>
  );
}
