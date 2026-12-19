import "@awesome.me/webawesome-pro/dist/components/checkbox/checkbox.js";
import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import "@awesome.me/webawesome-pro/dist/components/number-input/number-input.js";
import "@awesome.me/webawesome-pro/dist/components/radio/radio.js";
import "@awesome.me/webawesome-pro/dist/components/radio-group/radio-group.js";
import "@awesome.me/webawesome-pro/dist/components/switch/switch.js";
import { useMutation } from "@connectrpc/connect-query";
import type { FormEvent, ReactNode } from "react";
import { Link } from "react-router";
import { errorMetadata, errorReason } from "~/api/transport";
import { useProject, useRefresh } from "~/dashboard/context";
import { plural } from "~/data/format";
import type { PasswordAtSignUp, SignInPolicy } from "~/gen/emailauthn/admin/v1/sign_in_policy_pb";
import { SignInPolicyService } from "~/gen/emailauthn/admin/v1/sign_in_policy_service_pb";
import { EmailPreset } from "~/gen/emailauthn/v1/email_pb";
import { MfaMode } from "~/gen/emailauthn/v1/project_config_pb";
import { isStale } from "~/ui/Failure";
import { FieldHint } from "~/ui/FieldHint";
import { inputChecked, inputValue } from "~/ui/form";
import { Section } from "~/ui/Page";
import { toast } from "~/ui/toast";
import { ChoiceCards } from "./ChoiceCards";
import { presets } from "./copy";
import { useDraft } from "./draft";
import { PasskeyOrigins } from "./PasskeyOrigins";
import {
  hiddenBy,
  MFA_MODES,
  normalizeRpId,
  PASSWORD_AT_SIGN_UP,
  PASSWORD_MIN_LENGTH,
  policyErrors,
  policyFields,
  policyMessage,
  REAUTHENTICATION_MINUTES,
  type PolicyFields,
} from "./policy";
import { PolicySummary } from "./PolicySummary";
import { ResetSection } from "./ResetSection";
import { SaveBar } from "./SaveBar";

function PresetArt({ preset }: { preset: EmailPreset }) {
  return (
    <div
      aria-hidden="true"
      className="flex h-16 w-20 shrink-0 flex-col items-center justify-center gap-1.5 bg-lowered"
    >
      <span className="h-1.5 w-10 bg-quiet opacity-50" />
      {preset !== EmailPreset.LINK_ONLY && (
        <span className="flex gap-1">
          {[0, 1, 2, 3, 4, 5].map((digit) => (
            <span key={digit} className="h-3 w-2 bg-body opacity-70" />
          ))}
        </span>
      )}
      {preset !== EmailPreset.CODE_ONLY && <span className="h-3 w-12 bg-brand" />}
    </div>
  );
}

function Nested({ children }: { children: ReactNode }) {
  return <div className="flex flex-col gap-5 pl-5 line-l">{children}</div>;
}

type Flag = {
  [K in keyof PolicyFields]: PolicyFields[K] extends boolean ? K : never;
}[keyof PolicyFields];

export function PolicyForm({
  policy,
  providers,
  providersKnown,
}: {
  policy: SignInPolicy;
  providers: string[];
  providersKnown: boolean;
}) {
  const { isAdmin } = useProject();
  const refresh = useRefresh();
  const draft = useDraft(policyFields(policy), policy.etag);
  const fields = draft.value;
  const locked = !isAdmin;
  const origins = policy.passkeyOrigins.map((entry) => entry.origin);
  const errors = policyErrors(fields, origins, providers);
  const invalid = Object.keys(errors).length > 0;
  const rpId = normalizeRpId(fields.passkeyRpId);

  const update = useMutation(SignInPolicyService.method.updateSignInPolicy, {
    onMutate: () => fields,
    onSuccess: async (response, request, sent) => {
      draft.follow(request.signInPolicy?.etag ?? "", response.signInPolicy?.etag ?? "");
      await refresh();
      draft.settle(sent);
      toast.success("Sign-in methods saved. They apply from the next sign-in.");
    },
  });
  const reset = useMutation(SignInPolicyService.method.resetSignInPolicy, {
    onSuccess: async () => {
      await refresh();
      draft.reset();
      update.reset();
      toast.success("Sign-in methods reset to their defaults.");
    },
  });
  const reason = errorReason(update.error);
  const rpIdRefused = reason === "PASSKEY_RP_ID_INVALID" || reason === "PASSKEY_RP_ID_IN_USE";
  const rpIdError =
    errors.passkeyRpId ?? (rpIdRefused ? update.error?.rawMessage : undefined) ?? undefined;
  const set = (patch: Partial<PolicyFields>) => {
    draft.set(patch);
    if (update.error && !isStale(update.error)) update.reset();
  };
  const toggle = (key: Flag) => ({
    checked: fields[key],
    disabled: locked,
    onChange: (event: Event) => {
      const on = inputChecked(event);
      set({ ...(!on && hiddenBy(key, policyFields(policy))), [key]: on });
    },
  });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (invalid || !draft.dirty || update.isPending) return;
    update.mutate({
      signInPolicy: { name: policy.name, etag: draft.etag, ...policyMessage(fields) },
      updateMask: { paths: draft.paths },
    });
  };
  const several =
    reason === "ONE_EMAIL_PER_USER" ? Number(errorMetadata(update.error, "users")) : 0;
  let barError: unknown = rpIdRefused ? undefined : update.error;
  if (invalid) barError = new Error("Fix the fields marked above, then save");

  return (
    <>
      <form onSubmit={submit} noValidate>
        <PolicySummary
          fields={fields}
          providers={providers}
          providersKnown={providersKnown}
          error={errors.firstFactor}
        />

        <Section
          title="Email"
          description="A one-time code, a magic link, or both, sent to the user's address."
        >
          <div className="flex max-w-3xl flex-col gap-5">
            <wa-switch
              {...toggle("emailEnabled")}
              hint="Off: email is not offered at sign-in. It still proves a new address, resets a password, and confirms a social account."
            >
              Sign in by email
            </wa-switch>
            <ChoiceCards
              label="What the email carries"
              value={fields.emailPreset}
              columns=""
              disabled={locked}
              choices={presets.map((preset) => ({
                ...preset,
                art: <PresetArt preset={preset.value} />,
              }))}
              onChange={(emailPreset) => set({ emailPreset })}
            />
          </div>
        </Section>

        <Section
          title="Passwords"
          description="Length is the rule. A password is refused when it is too short or on a list of common passwords, never for lacking a symbol or a digit."
        >
          <div className="flex max-w-xl flex-col gap-5">
            <wa-switch
              {...toggle("passwordEnabled")}
              hint="Users may set a password and sign in with it. A forgotten password is reset by email."
            >
              Sign in with a password
            </wa-switch>
            {fields.passwordEnabled && (
              <Nested>
                <wa-number-input
                  label="Minimum length"
                  min={PASSWORD_MIN_LENGTH.low}
                  max={PASSWORD_MIN_LENGTH.high}
                  required
                  disabled={locked}
                  value={fields.passwordMinLength}
                  onInput={(event) => set({ passwordMinLength: inputValue(event) })}
                >
                  <span slot="end" className="text-sm text-quiet">
                    characters
                  </span>
                  <FieldHint
                    hint="8 to 64; the default is 15. A user who has a second factor needs only 8."
                    error={errors.passwordMinLength}
                  />
                </wa-number-input>
                <wa-radio-group
                  label="Password at sign-up"
                  value={String(fields.passwordAtSignUp)}
                  disabled={locked}
                  onChange={(event) =>
                    set({ passwordAtSignUp: Number(inputValue(event)) as PasswordAtSignUp })
                  }
                >
                  {PASSWORD_AT_SIGN_UP.map(([value, title, description]) => (
                    <wa-radio key={value} value={String(value)}>
                      <span className="font-medium">{title}</span>
                      <span className="text-quiet">: {description}</span>
                    </wa-radio>
                  ))}
                </wa-radio-group>
                <wa-switch
                  {...toggle("passwordBreachCheck")}
                  hint="Checks a new password, and a stored one at sign-in every 30 days, against Have I Been Pwned. A breached password must be changed. Off by default because it calls a third party: the first 5 characters of the password's SHA-1 hash leave this instance, never the password."
                >
                  Check passwords against known breaches
                </wa-switch>
              </Nested>
            )}
          </div>
        </Section>

        <Section
          title="Passkeys"
          description="A fingerprint, a face, or a device PIN. A passkey cannot be phished: it answers only to the domain it was made for."
        >
          <div className="flex max-w-3xl flex-col gap-5">
            <wa-switch
              {...toggle("passkeyEnabled")}
              hint="Users may add passkeys and sign in with one."
            >
              Sign in with a passkey
            </wa-switch>
            {fields.passkeyEnabled && (
              <Nested>
                <wa-input
                  className="max-w-xl"
                  label="Relying party ID"
                  autocomplete="off"
                  spellcheck={false}
                  required
                  disabled={locked}
                  value={fields.passkeyRpId}
                  onInput={(event) => set({ passkeyRpId: inputValue(event) })}
                >
                  <FieldHint
                    hint="The domain passkeys are bound to. A passkey made under one never works under another, so pick the broadest domain you will keep: example.com covers app.example.com and auth.example.com. It cannot change while passkeys exist under it."
                    error={rpIdError}
                  />
                </wa-input>
                {!errors.passkeyRpId && (
                  <PasskeyOrigins
                    policy={policy}
                    rpId={rpId}
                    rpIdSaved={rpId === policy.passkeyRpId}
                  />
                )}
                <wa-switch
                  {...toggle("passkeyEnrollmentPrompt")}
                  hint="After an email or password sign-in, a user with no passkey is offered one. Skipping it once ends the offer for that user."
                >
                  Offer a passkey after sign-in
                </wa-switch>
                <wa-switch
                  {...toggle("passkeySatisfiesMfa")}
                  hint="A passkey unlocked with a fingerprint, face, or PIN proves the device and the person, so it passes as both factors. Off: a passkey sign-in is still followed by a second factor."
                >
                  A passkey alone satisfies the second factor
                </wa-switch>
              </Nested>
            )}
          </div>
        </Section>

        <Section
          title="Second factor"
          description="A second proof after the first. Email is never the second factor, so a stolen mailbox alone does not open an account."
        >
          <div className="flex max-w-3xl flex-col gap-5">
            <ChoiceCards
              label="Multi-factor authentication"
              value={fields.mfa}
              columns="md:grid-cols-3"
              disabled={locked}
              choices={MFA_MODES}
              onChange={(mfa) => set({ mfa })}
            />
            {fields.mfa !== MfaMode.OFF && (
              <fieldset className="flex flex-col gap-3">
                <legend className="mb-3 font-medium">What counts as a second factor</legend>
                <wa-checkbox
                  {...toggle("mfaTotp")}
                  hint="A 6-digit code from an app such as 1Password, Google Authenticator, or Authy."
                >
                  Authenticator app
                </wa-checkbox>
                <wa-checkbox
                  {...toggle("mfaPasskey")}
                  hint={
                    fields.passkeyEnabled
                      ? "A passkey used after an email or password sign-in."
                      : "Counts only while passkeys are on, under Passkeys above."
                  }
                >
                  Passkey
                </wa-checkbox>
                <p className="text-sm text-quiet">
                  Recovery codes come with the first one a user sets up: ten single-use codes for
                  the day their device is lost.
                </p>
                {errors.mfa && (
                  <p role="alert" className="text-sm text-danger-text">
                    {errors.mfa}
                  </p>
                )}
              </fieldset>
            )}
          </div>
        </Section>

        <Section title="Sign-ups and accounts">
          <div className="flex max-w-xl flex-col gap-5">
            <wa-switch
              {...toggle("signUpsEnabled")}
              hint="Off: only existing users can sign in. An unknown address gets no email, and a social account with no user is turned away."
            >
              Allow sign-ups
            </wa-switch>
            <wa-switch
              {...toggle("autoLinkSocial")}
              hint="A social account whose provider verified its address signs in the user who already holds that address, and stays linked. Off: the user first confirms with a code sent to the address."
            >
              Link social accounts by verified address
            </wa-switch>
            <wa-switch
              {...toggle("oneEmailPerUser")}
              hint="A user has a single address, and changing it replaces the old one. Linking a social account never adds its address. Off: a user may verify up to 10 addresses and sign in with any of them."
            >
              One email per user
            </wa-switch>
            <wa-number-input
              label="Reauthentication window"
              min={REAUTHENTICATION_MINUTES.low}
              max={REAUTHENTICATION_MINUTES.high}
              required
              disabled={locked}
              value={fields.reauthenticationWindow}
              onInput={(event) => set({ reauthenticationWindow: inputValue(event) })}
            >
              <span slot="end" className="text-sm text-quiet">
                minutes
              </span>
              <FieldHint
                hint="How recently a user must have signed in to change a password, an address, or a factor themselves. Past it they prove who they are again. 1 to 1440; the default is 10."
                error={errors.reauthenticationWindow}
              />
            </wa-number-input>
          </div>
        </Section>

        <Section
          title="Notices"
          description="Emails that tell a user something happened on their account. They carry no code and no link to sign in."
        >
          <div className="flex max-w-xl flex-col gap-5">
            <wa-switch
              {...toggle("securityNotices")}
              hint="Sent when a password, an address, an authenticator app, recovery codes, a passkey, or a linked social account changes, so a change the user did not make does not go unseen."
            >
              Security notices
            </wa-switch>
            <wa-switch
              {...toggle("newDeviceNotices")}
              hint="Sent on a sign-in from a browser this user has not signed in with for 90 days. Off by default: a browser update can read as a new device."
            >
              New-device notices
            </wa-switch>
          </div>
        </Section>

        <SaveBar
          dirty={draft.dirty}
          pending={update.isPending}
          error={barError}
          message={
            several > 0 &&
            !invalid && (
              <>
                {plural(several, "user has", "users have")} more than one address, so One email per
                user cannot be turned on yet. Remove their other addresses first.{" "}
                <Link to="../users?addresses=several" className="underline">
                  See who
                </Link>
              </>
            )
          }
          what="This sign-in policy"
          onDiscard={() => {
            draft.reset();
            update.reset();
          }}
        />
      </form>
      {isAdmin && (
        <ResetSection
          what="This sign-in policy"
          title="Reset sign-in methods"
          description="Puts every setting on this page back to its default."
          confirmTitle="Reset the sign-in methods?"
          pending={reset.isPending}
          onReset={(handlers) => reset.mutate({ name: policy.name, etag: policy.etag }, handlers)}
        >
          Email sign-in goes back to a code and a link, and passwords, passkeys, and the second
          factor are turned off. Sign-ups open again, each user is held to one email, and every
          other setting here returns to its default. Users keep the passwords, passkeys, and
          authenticator apps they set up, and cannot sign in with a method that is off. Social
          providers stay as they are.
          {draft.dirty && " Your unsaved changes are discarded."}
        </ResetSection>
      )}
    </>
  );
}
