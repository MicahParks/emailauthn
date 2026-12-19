import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import { useQuery } from "@connectrpc/connect-query";
import type { ReactNode } from "react";
import { errorMessage, isUnanswerable } from "~/api/transport";
import type { SocialProviderTest } from "~/gen/emailauthn/dashboard/v1/social_provider_test_pb";
import { SocialProviderTestService } from "~/gen/emailauthn/dashboard/v1/social_provider_test_service_pb";
import { Code } from "~/ui/Code";
import { CodeBlock } from "~/ui/CodeBlock";
import { CopyValue } from "~/ui/CopyValue";
import { Definition, Section } from "~/ui/Page";
import { Loading } from "~/ui/Query";

export function providerSlug(testName: string): string {
  return testName.split("/")[3] ?? "";
}

function TestOutcome({ test, label }: { test: SocialProviderTest; label: string }) {
  if (!test.completeTime) {
    return (
      <wa-callout variant="neutral">
        {label} has not answered yet. If you closed its page before finishing, run the test again.
      </wa-callout>
    );
  }
  if (test.providerError) {
    return (
      <wa-callout variant="danger">
        <strong className="font-medium">{label} refused the sign-in.</strong> It said:{" "}
        <Code wrap="all">{test.providerError}</Code>. Check the client ID, the secret, and that the
        callback URL is registered there exactly.
      </wa-callout>
    );
  }
  let consequence = "A real sign-in with this account would go through.";
  if (test.email === "") {
    consequence =
      "A real sign-in with this account would fail: the provider sent no address, and a user needs one.";
  } else if (!test.emailVerified) {
    consequence =
      "A real sign-in would ask this user for a code sent to the address, because the provider did not say it is verified.";
  }
  return (
    <>
      <wa-callout variant={test.email === "" ? "warning" : "success"}>
        <strong className="font-medium">{label} answered.</strong> {consequence} Nothing was linked
        or saved.
      </wa-callout>
      <dl className="divide-y divide-line">
        <Definition term="Subject">
          <CopyValue value={test.subject} label="subject" wrap />
        </Definition>
        <Definition term="Address">
          {test.email === "" ? (
            <span className="text-quiet">None sent</span>
          ) : (
            <span className="inline-flex flex-wrap items-center gap-2">
              <span className="break-all">{test.email}</span>
              <wa-badge variant={test.emailVerified ? "success" : "warning"} appearance="filled">
                {test.emailVerified ? "Verified by the provider" : "Not verified"}
              </wa-badge>
            </span>
          )}
        </Definition>
        <Definition term="Claims">
          {test.claims ? (
            <CodeBlock code={JSON.stringify(test.claims, null, 2)} label="claims" />
          ) : (
            <span className="text-quiet">None sent</span>
          )}
        </Definition>
      </dl>
    </>
  );
}

export function SocialProviderTestResult({
  name,
  label,
  actions,
}: {
  name: string;
  label: string;
  actions: ReactNode;
}) {
  const result = useQuery(SocialProviderTestService.method.getSocialProviderTestResult, { name });
  let body: ReactNode = <Loading />;
  if (result.data?.test) body = <TestOutcome test={result.data.test} label={label} />;
  else if (isUnanswerable(result.error)) {
    body = (
      <wa-callout variant="neutral">
        This test result is gone. A result is kept for five minutes, then deleted.
      </wa-callout>
    );
  } else if (result.error) {
    body = <wa-callout variant="danger">{errorMessage(result.error)}</wa-callout>;
  }
  return (
    <Section
      title={`Test result: ${label}`}
      description="What the provider sent back to your test sign-in."
      actions={actions}
    >
      <div className="flex flex-col gap-4">{body}</div>
    </Section>
  );
}
