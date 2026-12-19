import { type EnrollData, type RecoveryCodesData, enrollStep, recoveryCodesStep } from "../../core/flow/enroll.js";
import type { FlowState } from "../../core/flow/machine.js";
import { socialStep } from "../../core/flow/social.js";
import type { SocialData } from "../../core/flow/social.js";
import { format } from "../../core/i18n/index.js";
import { type CodeInput, codeInput } from "../code-input.js";
import { h } from "../dom.js";
import { icon } from "../icons.js";
import { recoveryCodes, totpSetup } from "../enrollment.js";
import { actionRow, button, field, form, paragraph, region, submitButton, wayButton, working } from "../ui.js";
import type { StepViewFactory } from "./view.js";

export const enrollView: StepViewFactory = (host, initial) => {
  const { flow, text } = host;
  const { flow: first, method, totp } = initial.data as EnrollData;
  const offered = first.enrollment?.factors ?? [];
  const required = first.enrollment?.required === true;
  const error = region("alert");
  const busy = working(text.loading);
  const skip = button("link", text.notNow, () => void flow.send(enrollStep, "skip"));
  skip.element.hidden = !first.skippable;

  if (method === "totp" && totp) {
    const heading = host.heading(text.totpSetupTitle);
    const submit = submitButton(text.totpConfirm);
    const back = button("link", text.back, () => void flow.send(enrollStep, "back"));
    back.element.hidden = offered.length < 2 && required;
    const code: CodeInput = codeInput(6, { id: "totp", name: "totp" }, (value) => {
      code.invalid(false);
      if (value.length === 6) void flow.send(enrollStep, "confirm", { code: value });
    });
    const setup = h("div", {}, totpSetup(text, totp));
    const element = form(
      () => {
        if (code.input.value.length === 6) void flow.send(enrollStep, "confirm", { code: code.input.value });
      },
      heading,
      paragraph(text.totpSetupIntro),
      setup,
      error.element,
      field("totp", text.totpConfirmLabel, code.element),
      submit.element,
      actionRow(back.element, skip.element),
    );
    let key = totp.secret;
    let renewed = false;
    let shown: FlowState["error"] = null;
    return {
      element,
      stale: (state) => (state.data as EnrollData).method !== method,
      update: (state) => {
        const failure = state.error;
        const expired = failure?.reason === "TOTP_ENROLLMENT_EXPIRED";
        submit.busy(expired || state.busy === "confirm" || state.busy === "totp");
        const next = (state.data as EnrollData).totp;
        if (next && next.secret !== key) {
          key = next.secret;
          setup.replaceChildren(totpSetup(text, next));
          code.clear();
          renewed = true;
        } else if (state.busy === "confirm") renewed = false;
        error.set(failure && !expired ? host.failure(failure) : renewed ? text.errorTotpSetupExpired : "");
        if (failure === shown) return;
        shown = failure;
        // The key lasts ten minutes and the flow thirty: a setup that outlasted its key goes on with a new one.
        if (expired) queueMicrotask(() => void flow.send(enrollStep, "totp"));
        else if (failure) code.refuse();
      },
      focus: () => heading.focus(),
    };
  }

  const heading = host.heading(required ? text.enrollTitle : text.enrollOfferTitle);
  const totpWay = wayButton(text.enrollTotp, () => void flow.send(enrollStep, "totp"), icon("shield-halved"));
  const passkeyWay = wayButton(text.enrollPasskey, () => void flow.send(enrollStep, "passkey"), icon("key"));
  const choices = h(
    "div",
    { class: "step" },
    icon(required ? "shield-halved" : "key"),
    heading,
    paragraph(required ? text.enrollIntro : text.enrollOfferIntro),
    error.element,
    offered.includes("totp") && totpWay.element,
    offered.includes("passkey") && host.passkeys && passkeyWay.element,
    skip.element,
  );
  // A required authenticator app is the only way on: its key is on the way, so the choice never shows.
  const direct = required && offered.length === 1 && offered[0] === "totp";
  const element = h("div", {}, busy, choices);
  return {
    element,
    stale: (state) => (state.data as EnrollData).method !== method,
    update: (state) => {
      const waiting = direct && state.busy === "enter";
      busy.hidden = !waiting;
      choices.hidden = waiting;
      totpWay.busy(state.busy === "totp");
      passkeyWay.busy(state.busy === "passkey");
      skip.busy(state.busy === "skip");
      error.set(host.failure(state.error));
    },
    focus: () => heading.focus(),
  };
};

export const recoveryCodesView: StepViewFactory = (host, initial) => {
  const { flow, text } = host;
  const { codes } = initial.data as RecoveryCodesData;
  const heading = host.heading(text.recoveryCodesTitle);
  const error = region("alert");
  const done = button("primary", text.recoveryCodesDone, () => void flow.send(recoveryCodesStep, "continue"));
  return {
    element: h(
      "div",
      { class: "step" },
      heading,
      paragraph(text.recoveryCodesIntro),
      recoveryCodes(text, codes),
      error.element,
      done.element,
    ),
    update: (state) => {
      done.busy(state.busy === "continue");
      error.set(host.failure(state.error));
    },
    focus: () => heading.focus(),
  };
};

export const socialView: StepViewFactory = (host, initial) => {
  const { flow, text, config } = host;
  const { provider, result } = initial.data as SocialData;
  const name = config.socialProviders.find((social) => social.id === provider)?.displayName || provider;
  const status = working(result ? text.socialReturning : format(text.socialLeaving, { provider: name }));
  status.tabIndex = -1;
  const restart = button("link", text.startAgain, () => void flow.send(socialStep, "restart"));
  restart.element.hidden = result !== "";
  return {
    element: h("div", { class: "step" }, status, restart.element),
    update: () => undefined,
    focus: () => status.focus(),
  };
};
