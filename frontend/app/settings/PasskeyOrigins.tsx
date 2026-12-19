import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { useQuery } from "@connectrpc/connect-query";
import { Link } from "react-router";
import type { SignInPolicy } from "~/gen/emailauthn/admin/v1/sign_in_policy_pb";
import { SignInPolicyService } from "~/gen/emailauthn/admin/v1/sign_in_policy_service_pb";
import { Code } from "~/ui/Code";
import { CodeBlock, prettyJson } from "~/ui/CodeBlock";
import { originHost, sameSite } from "./policy";

export function PasskeyOrigins({
  policy,
  rpId,
  rpIdSaved,
}: {
  policy: SignInPolicy;
  rpId: string;
  rpIdSaved: boolean;
}) {
  const origins = policy.passkeyOrigins.map((entry) => entry.origin);
  const crossSite = origins.filter((origin) => !sameSite(origin, rpId));
  const ignored = rpIdSaved
    ? policy.passkeyOrigins.filter((entry) => entry.pastLabelLimit).map((entry) => entry.origin)
    : [];
  const selfServed = originHost(origins[0] ?? "") === rpId;
  const document = useQuery(
    SignInPolicyService.method.getPasskeyRelatedOrigins,
    { name: policy.name },
    { enabled: rpIdSaved && crossSite.length > 0 },
  );
  return (
    <div className="flex flex-col gap-3">
      <div>
        <h3 className="font-medium">Where passkeys work</h3>
        <p className="max-w-2xl text-sm text-quiet">
          The hosted sign-in page and each allowed origin under{" "}
          <Link to="../keys" className="font-medium text-brand-text hover:underline">
            API keys
          </Link>
          . A browser accepts a passkey on the relying party&rsquo;s own domain, and elsewhere only
          when that domain vouches for the page.
        </p>
      </div>
      <ul className="divide-y divide-line line" aria-label="Passkey origins">
        {origins.map((origin, index) => {
          const works = sameSite(origin, rpId);
          const past = ignored.includes(origin);
          return (
            <li
              key={origin}
              className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 px-3 py-2"
            >
              <span className="min-w-0">
                <Code wrap="all">{origin}</Code>
                {index === 0 && (
                  <span className="ml-2 text-xs text-quiet">hosted sign-in page</span>
                )}
              </span>
              <wa-badge
                variant={works ? "success" : past ? "danger" : "warning"}
                appearance="filled"
              >
                {works ? "Same site" : past ? "Past the fifth site" : "Needs the file below"}
              </wa-badge>
            </li>
          );
        })}
      </ul>
      {ignored.length > 0 && (
        <wa-callout variant="danger" size="s">
          Browsers read the sites in the file below only as far as the fifth, so a passkey fails on{" "}
          {ignored.length === 1 ? "the origin" : `the ${ignored.length} origins`} marked above. Keep
          the allowed origins on other sites to five
          {selfServed ? ", counting those of every project on this relying party ID" : ""}.
        </wa-callout>
      )}
      {crossSite.length > 0 && (
        <div className="flex flex-col gap-2">
          <p className="max-w-2xl text-sm text-pretty">
            {selfServed ? (
              <>
                This instance serves the file below at <Code>/.well-known/webauthn</Code>, so the
                origins on another site work without anything more from you.
              </>
            ) : (
              <>
                Serve this file as <Code>application/json</Code> at{" "}
                <Code wrap="all">https://{rpId}/.well-known/webauthn</Code>. Until it is there,
                passkeys fail on the origins marked above.
              </>
            )}
          </p>
          {rpIdSaved ? (
            document.data && (
              <CodeBlock
                code={prettyJson(document.data.content)}
                label="related origins file"
                wrap
              />
            )
          ) : (
            <p className="text-sm text-quiet">Save to see the file for the new relying party ID.</p>
          )}
        </div>
      )}
    </div>
  );
}
