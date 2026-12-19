import type { ReactNode } from "react";
import { DOCS_WEBHOOK_SIGNATURE_PATH } from "~/site";
import { Code } from "./Code";
import { Section } from "./Page";

const headers: [string, ReactNode][] = [
  ["EmailAuthn-Event", "The event type, such as user.created."],
  [
    "EmailAuthn-Event-Id",
    "The same on every retry of one event. Use it as your idempotency key and handle each ID once.",
  ],
  ["EmailAuthn-Delivery-Id", "This delivery to this endpoint. Quote it when asking for help."],
  [
    "EmailAuthn-Signature",
    <>
      <Code wrap="never">t=…,v1=…</Code>: a Unix timestamp and the signature made with it.
    </>,
  ],
];

export function WebhookVerifying() {
  return (
    <Section
      title="Verifying a delivery"
      description="Every delivery is a POST with a JSON body and four headers. Check the signature before you trust the body."
    >
      <dl className="divide-y divide-line">
        {headers.map(([name, meaning]) => (
          <div key={name} className="grid gap-1 py-3 sm:grid-cols-[14rem_1fr] sm:gap-4">
            <dt>
              <Code wrap="never">{name}</Code>
            </dt>
            <dd className="min-w-0 text-sm">{meaning}</dd>
          </div>
        ))}
      </dl>
      <ol className="mt-2 flex max-w-3xl list-decimal flex-col gap-2 pl-5 text-sm text-pretty">
        <li>
          Compute the HMAC-SHA256 of <Code wrap="never">{'"{t}.{body}"'}</Code> with the
          endpoint&rsquo;s signing secret: the timestamp, a dot, then the request body exactly as
          received.
        </li>
        <li>
          Compare the result, as hex, to <Code wrap="never">v1</Code> in constant time. Reject the
          delivery if they differ.
        </li>
        <li>
          Reject it if <Code wrap="never">t</Code> is more than five minutes old, so a captured
          delivery cannot be replayed later.
        </li>
        <li>
          Answer with a 2xx status within 10 seconds. Anything else is retried after 1m, 5m, 30m,
          2h, 6h, 12h, and 24h, and then the delivery is marked failed.
        </li>
      </ol>
      <p className="mt-4 text-sm">
        <a
          className="font-medium text-brand-text underline"
          href={DOCS_WEBHOOK_SIGNATURE_PATH}
          target="_blank"
          rel="noreferrer"
        >
          Read the webhook guide
        </a>
      </p>
    </Section>
  );
}
