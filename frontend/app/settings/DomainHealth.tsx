import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import "@awesome.me/webawesome-pro/dist/components/callout/callout.js";
import "@awesome.me/webawesome-pro/dist/components/divider/divider.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import type { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { faCircleCheck } from "@fortawesome/sharp-regular-svg-icons/faCircleCheck";
import { faCircleQuestion } from "@fortawesome/sharp-regular-svg-icons/faCircleQuestion";
import { faCircleXmark } from "@fortawesome/sharp-regular-svg-icons/faCircleXmark";
import { faGlobe } from "@fortawesome/sharp-regular-svg-icons/faGlobe";
import { faTriangleExclamation } from "@fortawesome/sharp-regular-svg-icons/faTriangleExclamation";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState, type FormEvent } from "react";
import { isNotFound } from "~/api/transport";
import { useProject, useRefresh } from "~/dashboard/context";
import type { Tone } from "~/data/event-groups";
import {
  DnsFindingStatus,
  DnsRecordKind,
  type DnsFinding,
} from "~/gen/emailauthn/admin/v1/domain_check_pb";
import type { EmailProvider } from "~/gen/emailauthn/admin/v1/email_provider_pb";
import { DomainCheckService } from "~/gen/emailauthn/admin/v1/domain_check_service_pb";
import { Code } from "~/ui/Code";
import { Failure } from "~/ui/Failure";
import { inputValue, lines } from "~/ui/form";
import { EmptyState, Section } from "~/ui/Page";
import { Failed, Loading } from "~/ui/Query";
import { Time } from "~/ui/Time";
import { providerLabel } from "./providers";

type Verdict = { label: string; icon: IconDefinition; variant: Tone };

const unknown: Verdict = { label: "Unknown", icon: faCircleQuestion, variant: "neutral" };

const verdicts: Partial<Record<DnsFindingStatus, Verdict>> = {
  [DnsFindingStatus.PASS]: { label: "Pass", icon: faCircleCheck, variant: "success" },
  [DnsFindingStatus.WARN]: { label: "Warning", icon: faTriangleExclamation, variant: "warning" },
  [DnsFindingStatus.FAIL]: { label: "Fail", icon: faCircleXmark, variant: "danger" },
};

const kinds: Partial<Record<DnsRecordKind, string>> = {
  [DnsRecordKind.SPF]: "SPF",
  [DnsRecordKind.DKIM]: "DKIM",
  [DnsRecordKind.DMARC]: "DMARC",
  [DnsRecordKind.MX]: "MX",
};

function Finding({ finding }: { finding: DnsFinding }) {
  const verdict = verdicts[finding.status] ?? unknown;
  return (
    <li className="grid gap-x-6 gap-y-2 py-4 first:pt-0 last:pb-0 sm:grid-cols-[8rem_minmax(0,1fr)]">
      <div className="flex items-center gap-3 sm:flex-col sm:items-start sm:gap-2">
        <h3 className="font-semibold">{kinds[finding.kind] ?? "Record"}</h3>
        <wa-badge variant={verdict.variant} appearance="filled-outlined">
          <FontAwesomeIcon slot="start" icon={verdict.icon} />
          {verdict.label}
        </wa-badge>
      </div>
      <div className="flex min-w-0 flex-col gap-2 text-sm">
        <p>{finding.message}</p>
        <dl className="grid gap-x-3 gap-y-1 text-quiet sm:grid-cols-[4.5rem_minmax(0,1fr)]">
          <dt>Queried</dt>
          <dd className="font-mono text-[0.8125rem] break-all text-body">{finding.host}</dd>
          <dt>Found</dt>
          <dd className="font-mono text-[0.8125rem] break-all text-body">
            {finding.value || <span className="font-sans text-quiet">Nothing</span>}
          </dd>
        </dl>
        {finding.recommendation && (
          <p>
            <span className="font-medium">What to do:</span> {finding.recommendation}
          </p>
        )}
      </div>
    </li>
  );
}

export function DomainHealth({ provider }: { provider: EmailProvider }) {
  const { project } = useProject();
  const refresh = useRefresh();
  const name = `${project.name}/domainCheck`;
  const domain = provider.fromAddress.slice(provider.fromAddress.lastIndexOf("@") + 1);
  const [typed, setTyped] = useState<string | null>(null);
  const query = useQuery(DomainCheckService.method.getDomainCheck, { name });
  const check = isNotFound(query.error) ? undefined : query.data?.domainCheck;
  const selectors = typed ?? check?.dkimSelectors.join(", ") ?? "";
  const stale = check
    ? check.providerKind !== provider.kind
      ? `This check expected ${providerLabel(check.providerKind)}'s records; the provider is now ${providerLabel(provider.kind)}. Check DNS again.`
      : check.domain !== domain
        ? `The from address moved to ${domain} after this check. Check DNS again.`
        : ""
    : "";

  const run = useMutation(DomainCheckService.method.runDomainCheck, {
    onMutate: () => typed,
    onSuccess: async (_response, _request, sent) => {
      await refresh();
      setTyped((current) => (current === sent ? null : current));
    },
  });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (run.isPending) return;
    run.mutate({ name, dkimSelectors: lines(selectors) });
  };

  let body = <Loading rows={4} />;
  if (check) {
    body = (
      <div className="flex flex-col gap-5">
        <p className="text-sm text-quiet">
          <Code className="text-body">{check.domain}</Code> for {providerLabel(check.providerKind)},
          checked <Time value={check.checkTime} />
        </p>
        {stale && (
          <wa-callout variant="warning" size="s">
            {stale}
          </wa-callout>
        )}
        <ul className="divide-y divide-line">
          {check.findings.map((finding) => (
            <Finding key={`${finding.kind}.${finding.host}`} finding={finding} />
          ))}
        </ul>
      </div>
    );
  } else if (isNotFound(query.error)) {
    body = (
      <EmptyState icon={faGlobe} title="Not checked yet">
        Check DNS looks up the SPF, DKIM, DMARC, and MX records for {domain} and says what to fix so
        your emails reach the inbox.
      </EmptyState>
    );
  } else if (query.error) {
    body = <Failed error={query.error} retry={query.refetch} />;
  }

  return (
    <Section
      title="Sending-domain health"
      description="The DNS records that let receivers trust email from your domain."
    >
      <div className="flex flex-col gap-5">
        {body}
        <wa-divider style={{ "--spacing": "0" }}></wa-divider>
        <form onSubmit={submit} className="flex flex-col gap-2">
          <div className="flex flex-wrap items-end gap-2">
            <wa-input
              className="min-w-0 flex-1 basis-64 sm:max-w-sm"
              label="Extra DKIM selectors"
              placeholder="selector1, selector2"
              spellcheck={false}
              value={selectors}
              onInput={(event) => setTyped(inputValue(event))}
            />
            <wa-button type="submit" appearance="outlined" loading={run.isPending}>
              Check DNS
            </wa-button>
          </div>
          <p className="max-w-2xl text-sm text-quiet">
            Your provider's usual selectors are tried on their own. Add yours, separated by commas,
            when the provider names them per account, as Amazon SES and Postmark do.
          </p>
          <Failure error={run.error} />
        </form>
      </div>
    </Section>
  );
}
