import type { FlowState } from "../../core/flow/machine.js";
import {
  type FactorData,
  type NewPasswordData,
  chooseStep,
  newPasswordStep,
  passwordStep,
} from "../../core/flow/password.js";
import { type SecondFactor, type SecondFactorData, secondFactorStep, secondFactors } from "../../core/flow/second.js";
import { fill } from "../../core/i18n/index.js";
import { type CodeInput, codeInput } from "../code-input.js";
import { h } from "../dom.js";
import { icon } from "../icons.js";
import {
  actionRow,
  button,
  field,
  form,
  newPasswordField,
  paragraph,
  passwordField,
  region,
  submitButton,
  textInput,
  usernameField,
  wayButton,
} from "../ui.js";
import { type StepViewFactory, flowTitle, ownFlow } from "./view.js";
import { otherWays } from "./ways.js";

/** The first factor of a known address: its password when the flow takes one, and every other way the flow offers. */
function factorView(step: typeof passwordStep | typeof chooseStep): StepViewFactory {
  return (host, initial) => {
    const { flow, text } = host;
    const { flow: first } = initial.data as FactorData;
    const typed = step === passwordStep;
    const signingIn = first.intent === "sign-in";
    const emailed = first.factors.find((factor) => factor.startsWith("email-"));
    const emailLabel = (code: string, link: string) => (emailed === "email-link" || host.linkOnly ? link : code);
    const heading = host.heading(flowTitle(host, first));
    const error = region("alert");
    const password = passwordField(text, {
      id: "password",
      label: text.passwordLabel,
      autocomplete: "current-password",
    });
    const submit = submitButton(signingIn ? text.codeSubmit : text.continue);
    const forgot = button("link", text.passwordForgot, () => void flow.send(step, "forgot"));
    const email = typed
      ? button("link", emailLabel(text.emailInstead, text.emailInsteadLink), () => void flow.send(step, "email"))
      : wayButton(
          emailLabel(text.emailSubmit, text.emailSubmitLink),
          () => void flow.send(step, "email"),
          icon("envelope"),
        );
    const change = button("link", text.useAnother, () => void flow.send(step, "change"));
    const ways = otherWays(
      host,
      {
        passkey: first.factors.includes("passkey") && host.passkeys ? () => void flow.send(step, "passkey") : null,
        passkeyLabel: text.passkeyUse,
        social: first.factors.includes("social") ? (provider) => void flow.send(step, "social", { provider }) : null,
      },
      typed || emailed !== undefined,
    );
    ways.offerPasskey(true);
    const element = form(
      () => {
        if (typed && password.input.value !== "") void flow.send(step, "submit", { password: password.input.value });
      },
      heading,
      paragraph(
        fill(typed ? text.passwordIntro : text.chooseIntro, { email: h("strong", { part: "email" }, first.email) }),
      ),
      error.element,
      typed && usernameField(first.email),
      typed && password.element,
      typed && submit.element,
      !typed && emailed && email.element,
      host.captcha,
      actionRow(
        typed && signingIn && forgot.element,
        typed && emailed && email.element,
        !ownFlow(first) && change.element,
      ),
      ways.element,
    );
    let shown: FlowState["error"] = null;
    return {
      element,
      update: (state) => {
        submit.busy(state.busy === "submit");
        forgot.busy(state.busy === "forgot");
        email.busy(state.busy === "email");
        ways.update(state);
        password.input.readOnly = state.busy === "submit";
        if (state.error !== shown) {
          error.set(host.failure(state.error));
          const wrong = state.error?.reason === "PASSWORD_INCORRECT";
          password.invalid(wrong);
          if (wrong) {
            password.input.value = "";
            password.input.focus();
          }
          shown = state.error;
        }
      },
      focus: () => (typed ? password.input : heading).focus(),
    };
  };
}

export const passwordView = factorView(passwordStep);
export const chooseView = factorView(chooseStep);

export const newPasswordView: StepViewFactory = (host, initial) => {
  const { flow, text, config } = host;
  const { flow: first } = initial.data as NewPasswordData;
  const reason = first.passwordChangeReason;
  const heading = host.heading(reason === "sign-up" ? text.newPasswordTitleSignUp : text.newPasswordTitle);
  const why = reason === "required" ? text.newPasswordRequired : reason === "breached" ? text.newPasswordBreached : "";
  const error = region("alert");
  const password = newPasswordField(text, config);
  const submit = submitButton(text.newPasswordSubmit);
  const skip = button("link", text.notNow, () => void flow.send(newPasswordStep, "skip"));
  skip.element.hidden = !first.skippable;
  const element = form(
    () => {
      if (password.input.value !== "") void flow.send(newPasswordStep, "submit", { password: password.input.value });
    },
    heading,
    why !== "" && paragraph(why),
    error.element,
    usernameField(first.email),
    password.element,
    submit.element,
    skip.element,
  );
  let shown: FlowState["error"] = null;
  return {
    element,
    update: (state) => {
      submit.busy(state.busy === "submit");
      skip.busy(state.busy === "skip");
      if (state.error === shown) return;
      error.set(host.failure(state.error));
      const refused = state.error?.reason.startsWith("PASSWORD_") ?? false;
      password.invalid(refused);
      if (refused) password.input.focus();
      shown = state.error;
    },
    focus: () => password.input.focus(),
  };
};

export const secondFactorView: StepViewFactory = (host, initial) => {
  const { flow, text } = host;
  const { flow: first, method } = initial.data as SecondFactorData;
  const heading = host.heading(text.secondTitle);
  const error = region("alert");
  const submit = submitButton(text.verify);
  const passkey = button("primary", text.passkeyUse, () => void flow.send(secondFactorStep, "passkey"));
  const restart = button("link", text.startAgain, () => void flow.send(secondFactorStep, "restart"));
  const labels: Record<SecondFactor, string> = {
    totp: text.useTotp,
    passkey: text.passkeyUse,
    "recovery-code": text.useRecoveryCode,
  };
  const others = secondFactors
    .filter((factor) => factor !== method && first.factors.includes(factor))
    .filter((factor) => factor !== "passkey" || host.passkeys !== null)
    .map((factor) => button("link", labels[factor], () => void flow.send(secondFactorStep, "use", { method: factor })));
  let code: CodeInput | undefined;
  const recovery = textInput("recovery-code", {
    class: "input code-text",
    type: "text",
    autocomplete: "off",
    autocapitalize: "none",
    spellcheck: "false",
    "aria-describedby": "intro",
  });
  const typed = (): string => (method === "totp" ? (code?.input.value ?? "") : recovery.value.trim());
  const send = () => {
    if (method === "passkey") void flow.send(secondFactorStep, "passkey");
    else if (typed() !== "") void flow.send(secondFactorStep, "submit", { code: typed() });
  };
  if (method === "totp") {
    code = codeInput(6, { id: "totp", name: "totp", "aria-describedby": "intro" }, (value) => {
      code?.invalid(false);
      if (value.length === 6) send();
    });
  }
  const intro = { totp: text.totpIntro, passkey: text.passkeyIntro, "recovery-code": text.recoveryIntro }[method];
  const element = form(
    send,
    icon("shield-halved"),
    heading,
    paragraph(intro, "text", "intro"),
    error.element,
    code && field("totp", text.totpLabel, code.element),
    method === "recovery-code" && field("recovery-code", text.recoveryLabel, recovery),
    method === "passkey" ? passkey.element : submit.element,
    actionRow(...others.map((other) => other.element), !ownFlow(first) && restart.element),
  );
  let shown: FlowState["error"] = null;
  return {
    element,
    stale: (state) => (state.data as SecondFactorData).method !== method,
    update: (state) => {
      submit.busy(state.busy === "submit");
      passkey.busy(state.busy === "passkey");
      if (state.error === shown) return;
      error.set(host.failure(state.error));
      if (state.error && method !== "passkey") {
        recovery.setAttribute("aria-invalid", "true");
        if (code) code.refuse();
        else recovery.focus();
      }
      shown = state.error;
    },
    focus: () => (method === "passkey" ? heading : (code?.input ?? recovery)).focus(),
  };
};
