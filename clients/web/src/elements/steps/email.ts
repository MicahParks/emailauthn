import { emailStep } from "../../core/flow/email.js";
import type { FlowState } from "../../core/flow/machine.js";
import { type EmailData, takesAddress } from "../../core/flow/shared.js";
import { format } from "../../core/i18n/index.js";
import { button, field, form, paragraph, region, submitButton, textInput } from "../ui.js";
import type { StepViewFactory } from "./view.js";
import { otherWays } from "./ways.js";

export const emailView: StepViewFactory = (host) => {
  const { flow, text, config } = host;
  const factors = config.firstFactors;
  const password = factors.includes("password");
  const addressed = takesAddress(factors);
  const passkeys = factors.includes("passkey") ? host.passkeys : null;
  const input = textInput("email", {
    type: "email",
    autocomplete: passkeys ? "username webauthn" : "email",
    inputmode: "email",
    autocapitalize: "none",
    spellcheck: "false",
    "aria-describedby": "intro",
  });
  const error = region("alert");
  const submit = submitButton(password ? text.continue : host.linkOnly ? text.emailSubmitLink : text.emailSubmit);
  const back = button("link", "", () => void flow.send(emailStep, "back"));
  const ways = otherWays(
    host,
    {
      passkey: passkeys && (() => void flow.send(emailStep, "passkey")),
      passkeyLabel: text.passkeySignIn,
      social: factors.includes("social") ? (provider) => void flow.send(emailStep, "social", { provider }) : null,
    },
    addressed,
  );
  // Where the browser offers passkeys in the address field's autofill, the field is the way in.
  ways.offerPasskey(!addressed);
  if (addressed) void passkeys?.autofill().then((offered) => ways.offerPasskey(!offered));
  const intro = !addressed
    ? text.emailIntroChoose
    : password
      ? text.emailIntroPassword
      : host.linkOnly
        ? text.emailIntroLink
        : text.emailIntro;
  const heading = host.heading(host.title);
  const element = form(
    () => {
      if (addressed) void flow.send(emailStep, "submit", { email: input.value });
    },
    heading,
    paragraph(intro, "quiet", "intro"),
    error.element,
    addressed && field("email", text.emailLabel, input),
    addressed && host.captcha,
    addressed && submit.element,
    back.element,
    ways.element,
  );
  let shown: FlowState["error"] | undefined;
  return {
    element,
    update: (state) => {
      const data = state.data as EmailData;
      if (shown === undefined) input.value = data.email;
      submit.busy(state.busy === "submit");
      ways.update(state);
      back.element.hidden = !data.pending;
      if (data.pending) {
        const template = data.pending.step === "code" ? text.backToCode : text.backToLink;
        back.label(format(template, { email: data.pending.data.flow.email }));
      }
      if (state.error !== shown) {
        error.set(host.failure(state.error));
        input.setAttribute("aria-invalid", String(state.error?.reason === "EMAIL_INVALID"));
        if (state.error && shown !== undefined && addressed) input.focus();
      }
      shown = state.error;
    },
    focus: () => (addressed ? input : heading).focus(),
  };
};
