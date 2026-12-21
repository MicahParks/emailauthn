import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/number-input/number-input.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { type FormEvent, useState } from "react";
import { useProject, useRefresh } from "~/dashboard/context";
import type { AbuseRules } from "~/gen/emailauthn/admin/v1/abuse_rules_pb";
import { AbuseRulesService } from "~/gen/emailauthn/admin/v1/abuse_rules_service_pb";
import { CaptchaProvider } from "~/gen/emailauthn/v1/email_pb";
import { useDraft } from "~/settings/draft";
import { AdminNote } from "~/settings/notes";
import { ResetSection } from "~/settings/ResetSection";
import { SaveBar } from "~/settings/SaveBar";
import { Confirm } from "~/ui/Confirm";
import { useChangedElsewhere } from "~/ui/Failure";
import { FieldHint } from "~/ui/FieldHint";
import { inputChecked, inputValue, keptSecretHint } from "~/ui/form";
import { ListEditor } from "~/ui/ListEditor";
import { PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { toast } from "~/ui/toast";
import { PAGE_DOCS } from "~/site";

const captchaProviders: [CaptchaProvider, string][] = [
  [CaptchaProvider.NONE, "None"],
  [CaptchaProvider.TURNSTILE, "Cloudflare Turnstile"],
  [CaptchaProvider.RECAPTCHA, "Google reCAPTCHA"],
  [CaptchaProvider.HCAPTCHA, "hCaptcha"],
];

const hourlyLimits = [
  {
    field: "challengesPerEmailPerHour",
    label: "Challenges per address, per hour",
    off: "anyone can have any number of emails sent to one address.",
  },
  {
    field: "challengesPerIpPerHour",
    label: "Challenges per IP address, per hour",
    off: "one client can have emails sent to any number of addresses.",
  },
  {
    field: "failedSignInsPerIpPerHour",
    label: "Failed sign-ins per IP address, per hour",
    off: "one client can keep trying passwords and codes across your users.",
  },
] as const;

function isOff(value: string): boolean {
  return value.trim() !== "" && Number(value) === 0;
}

function HourlyLimit({
  label,
  hint,
  disabled,
  value,
  onInput,
}: {
  label: string;
  hint: string;
  disabled: boolean;
  value: string;
  onInput: (value: string) => void;
}) {
  const off = isOff(value);
  return (
    <wa-number-input
      hint={hint}
      min={0}
      max={10000}
      required
      disabled={disabled}
      value={value}
      onInput={(event) => onInput(inputValue(event))}
    >
      <span slot="label">
        {label}
        {off && (
          <wa-badge variant="warning" appearance="filled-outlined" className="ml-2">
            Disabled
          </wa-badge>
        )}
      </span>
    </wa-number-input>
  );
}

function AbuseRulesForm({ rules }: { rules: AbuseRules }) {
  const { isAdmin } = useProject();
  const refresh = useRefresh();
  const locked = !isAdmin;
  const savedProvider = rules.captchaProvider || CaptchaProvider.NONE;
  const draft = useDraft(
    {
      challengesPerEmailPerHour: String(rules.challengesPerEmailPerHour),
      challengesPerIpPerHour: String(rules.challengesPerIpPerHour),
      failedSignInsPerIpPerHour: String(rules.failedSignInsPerIpPerHour),
      captchaProvider: savedProvider as CaptchaProvider,
      captchaSiteKey: rules.captchaSiteKey,
      captchaSecret: "",
    },
    rules.etag,
  );
  const form = draft.value;
  const changed = useChangedElsewhere("These abuse rules");
  const secretKept = rules.captchaSecretSet && form.captchaProvider === savedProvider;
  const siteKeyError = /\s/.test(form.captchaSiteKey.trim())
    ? "A site key has no spaces. Paste it as your provider shows it."
    : undefined;

  const update = useMutation(AbuseRulesService.method.updateAbuseRules, {
    onMutate: () => form,
    onSuccess: async (response, request, sent) => {
      draft.follow(request.abuseRules?.etag ?? "", response.abuseRules?.etag ?? "");
      await refresh();
      draft.settle(sent);
      toast.success("Abuse rules saved.");
    },
  });
  const apply = useMutation(AbuseRulesService.method.updateAbuseRules, {
    onSuccess: async (response, request) => {
      draft.follow(request.abuseRules?.etag ?? "", response.abuseRules?.etag ?? "");
      await refresh();
    },
    onError: changed.onError,
  });
  const reset = useMutation(AbuseRulesService.method.resetAbuseRules, {
    onSuccess: async () => {
      await refresh();
      draft.reset();
      update.reset();
      toast.success("Abuse rules reset to their defaults.");
    },
  });
  const disposable = apply.variables?.abuseRules?.blockDisposableEmails;
  const blockDisposable =
    apply.isPending && disposable !== undefined ? disposable : rules.blockDisposableEmails;

  const [confirming, setConfirming] = useState(false);
  const [turnedOff, setTurnedOff] = useState<(typeof hourlyLimits)[number][]>([]);
  const emailsUnlimited = turnedOff.some(({ field }) => field !== "failedSignInsPerIpPerHour");

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (siteKeyError || update.isPending) return;
    const off = hourlyLimits.filter(({ field }) => rules[field] !== 0 && isOff(form[field]));
    if (off.length === 0) {
      save();
      return;
    }
    setTurnedOff(off);
    setConfirming(true);
  };
  const save = () => {
    setConfirming(false);
    update.mutate({
      abuseRules: {
        name: rules.name,
        etag: draft.etag,
        challengesPerEmailPerHour: Number(form.challengesPerEmailPerHour),
        challengesPerIpPerHour: Number(form.challengesPerIpPerHour),
        failedSignInsPerIpPerHour: Number(form.failedSignInsPerIpPerHour),
        captchaProvider: form.captchaProvider,
        captchaSiteKey: form.captchaSiteKey.trim(),
        captchaSecret: form.captchaSecret,
      },
      updateMask: { paths: draft.paths },
    });
  };

  return (
    <>
      {changed.notice}
      <Section
        title="Email domains"
        description="Checked first. A subdomain matches its parent, and each change here is saved as you make it."
      >
        <div className="flex flex-col gap-8">
          <div className="flex max-w-xl flex-col gap-3">
            <div>
              <h3 className="font-medium">Allowed domains</h3>
              <p className="max-w-2xl text-sm text-quiet">
                When any are listed, only addresses at these domains can request a code or link. Use
                it for an internal tool or a closed beta.
              </p>
            </div>
            <ListEditor
              label="Add an allowed domain"
              placeholder="example.com"
              values={rules.allowedEmailDomains}
              disabled={locked}
              pending={apply.isPending}
              emptyText="None listed, so every domain is allowed."
              onChange={(allowedEmailDomains, added) =>
                apply.mutate(
                  {
                    abuseRules: { name: rules.name, etag: rules.etag, allowedEmailDomains },
                    updateMask: { paths: ["allowed_email_domains"] },
                  },
                  { onSuccess: added },
                )
              }
            />
          </div>
          <div className="flex max-w-xl flex-col gap-3">
            <div>
              <h3 className="font-medium">Blocked domains</h3>
              <p className="max-w-2xl text-sm text-quiet">
                Addresses at these domains are refused. Use it for a domain that keeps sending you
                fake sign-ups.
              </p>
            </div>
            <ListEditor
              label="Add a blocked domain"
              placeholder="example.net"
              values={rules.blockedEmailDomains}
              disabled={locked}
              pending={apply.isPending}
              emptyText="None listed."
              onChange={(blockedEmailDomains, added) =>
                apply.mutate(
                  {
                    abuseRules: { name: rules.name, etag: rules.etag, blockedEmailDomains },
                    updateMask: { paths: ["blocked_email_domains"] },
                  },
                  { onSuccess: added },
                )
              }
            />
          </div>
          <wa-switch
            checked={blockDisposable}
            disabled={locked || apply.isPending}
            hint="Refuses about 10,000 known throwaway email domains, which are a common source of fake accounts."
            onChange={(event) =>
              apply.mutate({
                abuseRules: {
                  name: rules.name,
                  etag: rules.etag,
                  blockDisposableEmails: inputChecked(event),
                },
                updateMask: { paths: ["block_disposable_emails"] },
              })
            }
          >
            Block disposable addresses
          </wa-switch>
        </div>
      </Section>

      <form onSubmit={submit}>
        <Section
          title="CAPTCHA"
          description="Checked second, and only for calls made with a publishable key, which come from browsers and apps that anyone can script. Calls with a secret key are never asked."
        >
          <div className="flex max-w-xl flex-col gap-5">
            <wa-radio-group
              label="Provider"
              hint="A sign-in page shows the provider's widget and sends its token as captcha_token."
              value={String(form.captchaProvider)}
              disabled={locked}
              onChange={(event) => {
                const captchaProvider = Number(inputValue(event)) as CaptchaProvider;
                draft.set({
                  captchaProvider,
                  captchaSiteKey: captchaProvider === savedProvider ? rules.captchaSiteKey : "",
                  captchaSecret: "",
                });
              }}
            >
              {captchaProviders.map(([value, label]) => (
                <wa-radio key={value} value={String(value)}>
                  {label}
                </wa-radio>
              ))}
            </wa-radio-group>
            {form.captchaProvider !== CaptchaProvider.NONE && (
              <>
                <wa-input
                  label="Site key"
                  autocomplete="off"
                  spellcheck={false}
                  maxlength={500}
                  required
                  disabled={locked}
                  value={form.captchaSiteKey}
                  onInput={(event) => draft.set({ captchaSiteKey: inputValue(event) })}
                >
                  <FieldHint
                    hint="The public key from your CAPTCHA provider. The hosted sign-in page shows the widget with it, and your own pages read it from GetProjectConfig."
                    error={siteKeyError}
                  />
                </wa-input>
                <wa-input
                  label="Secret key"
                  type="password"
                  password-toggle
                  autocomplete="off"
                  hint={
                    secretKept
                      ? keptSecretHint(rules.captchaSecretHint)
                      : "The secret key from your CAPTCHA provider. It is stored encrypted and never shown again."
                  }
                  required={!secretKept}
                  disabled={locked}
                  value={form.captchaSecret}
                  onInput={(event) => draft.set({ captchaSecret: inputValue(event) })}
                />
              </>
            )}
          </div>
        </Section>

        <Section
          title="Rate limits"
          description="Counted per clock hour. A challenge over its limit is refused before any email is sent; a failed sign-in over its limit stops that IP address from trying again until the hour ends. A limit of 0 turns it off."
        >
          <div className="flex max-w-xl flex-col gap-5">
            <HourlyLimit
              label={hourlyLimits[0].label}
              hint="Keeps one inbox from being flooded, and bounds how many codes an attacker can guess at. The default is 5."
              disabled={locked}
              value={form.challengesPerEmailPerHour}
              onInput={(challengesPerEmailPerHour) => draft.set({ challengesPerEmailPerHour })}
            />
            <HourlyLimit
              label={hourlyLimits[1].label}
              hint="Keeps one client from requesting codes for many addresses. The default is 30. A secret-key call counts the end user IP address you forward, or nothing if you send none."
              disabled={locked}
              value={form.challengesPerIpPerHour}
              onInput={(challengesPerIpPerHour) => draft.set({ challengesPerIpPerHour })}
            />
            <HourlyLimit
              label={hourlyLimits[2].label}
              hint="Wrong passwords, codes, and second factors from one IP address, across every user of the project. It slows an attacker who tries one password on many accounts. The default is 100. A secret-key call counts the end user IP address you forward; one that forwards none is not counted."
              disabled={locked}
              value={form.failedSignInsPerIpPerHour}
              onInput={(failedSignInsPerIpPerHour) => draft.set({ failedSignInsPerIpPerHour })}
            />
          </div>
        </Section>

        <SaveBar
          dirty={draft.dirty}
          pending={update.isPending}
          error={update.error}
          what="These abuse rules"
          onDiscard={() => {
            draft.reset();
            update.reset();
          }}
        />
      </form>

      <Confirm
        open={confirming}
        title={turnedOff.length === 1 ? "Turn off this limit?" : "Turn off these limits?"}
        confirmLabel={turnedOff.length === 1 ? "Turn off limit" : "Turn off limits"}
        danger
        onConfirm={save}
        onClose={() => setConfirming(false)}
      >
        <p>
          {emailsUnlimited ? "0 means no limit, not zero emails." : "0 means no limit."} With 0:
        </p>
        <ul className="mt-2 flex list-disc flex-col gap-1 pl-5">
          {turnedOff.map(({ field, label, off }) => (
            <li key={field}>
              <strong className="font-medium">{label}</strong>: {off}
            </li>
          ))}
        </ul>
      </Confirm>

      {isAdmin && (
        <ResetSection
          what="These abuse rules"
          title="Reset abuse rules"
          description="Puts every rule on this page back to its default."
          confirmTitle="Reset the abuse rules?"
          pending={reset.isPending}
          onReset={(handlers) => reset.mutate({ name: rules.name, etag: rules.etag }, handlers)}
        >
          The allowed and blocked domains are cleared, disposable addresses are allowed again, the
          CAPTCHA provider and its keys are removed, and the rate limits go back to their defaults.
          {draft.dirty && " Your unsaved changes are discarded."}
        </ResetSection>
      )}
    </>
  );
}

export default function ProjectAbuse() {
  const { project } = useProject();
  const rules = useQuery(AbuseRulesService.method.getAbuseRules, {
    name: `${project.name}/abuseRules`,
  });
  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.abuse}
        title="Abuse rules"
        description="What this project refuses before it stores a challenge or sends an email. A refusal says nothing about whether the address has an account."
      />
      <AdminNote />
      <QueryView query={rules}>
        {(data) => data.abuseRules && <AbuseRulesForm rules={data.abuseRules} />}
      </QueryView>
    </>
  );
}
