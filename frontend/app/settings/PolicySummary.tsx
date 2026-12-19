import "@awesome.me/webawesome-pro/dist/components/badge/badge.js";
import { PasswordAtSignUp } from "~/gen/emailauthn/admin/v1/sign_in_policy_pb";
import { MfaMode } from "~/gen/emailauthn/v1/project_config_pb";
import { Definition, Section } from "~/ui/Page";
import { firstFactors, secondFactors, type PolicyFields } from "./policy";

function Factors({ factors }: { factors: string[] }) {
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5">
      {factors.map((factor) => (
        <wa-badge key={factor} variant="neutral" appearance="filled">
          {factor}
        </wa-badge>
      ))}
    </span>
  );
}

export function PolicySummary({
  fields,
  providers,
  providersKnown,
  error,
}: {
  fields: PolicyFields;
  providers: string[];
  providersKnown: boolean;
  error: string | undefined;
}) {
  const first = firstFactors(fields, providers);
  const second = secondFactors(fields);
  const passkeySkips =
    second.length > 0 && fields.passkeyEnabled && fields.passkeySatisfiesMfa
      ? " A passkey sign-in already counts as both."
      : "";
  let newUsers = "Only existing users can sign in. An unknown address gets no email.";
  if (fields.signUpsEnabled) {
    newUsers = "Anyone can sign up by proving an address.";
    if (fields.passwordEnabled && fields.passwordAtSignUp === PasswordAtSignUp.OPTIONAL) {
      newUsers = "Anyone can sign up by proving an address, and is offered a password.";
    }
    if (fields.passwordEnabled && fields.passwordAtSignUp === PasswordAtSignUp.REQUIRED) {
      newUsers = "Anyone can sign up by proving an address and setting a password.";
    }
  }
  return (
    <Section
      title="What a user is asked for"
      description="This follows the form below, so it shows a change before you save it."
    >
      <dl className="-my-3 divide-y divide-line">
        <Definition term="To sign in, one of">
          {first.length > 0 ? (
            <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-1.5">
              <Factors factors={first} />
              {!providersKnown && (
                <span className="text-quiet">and any social provider that is on</span>
              )}
            </span>
          ) : (
            <span role="alert" className="text-danger-text">
              {error ?? "Nothing is on."}
            </span>
          )}
        </Definition>
        <Definition term="Then a second factor">
          {fields.mfa === MfaMode.OFF && <span className="text-quiet">Never asked.</span>}
          {fields.mfa !== MfaMode.OFF && second.length === 0 && (
            <span className="text-danger-text">None that a user could set up.</span>
          )}
          {second.length > 0 && (
            <span className="flex flex-col gap-1.5">
              <Factors factors={second} />
              <span className="text-quiet">
                {fields.mfa === MfaMode.REQUIRED
                  ? "Asked of every user."
                  : "Asked only of users who set one up."}
                {passkeySkips}
              </span>
            </span>
          )}
        </Definition>
        <Definition term="New users">{newUsers}</Definition>
      </dl>
    </Section>
  );
}
