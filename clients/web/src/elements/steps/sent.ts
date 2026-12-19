import { codeStep, confirmEmailStep, linkStep } from "../../core/flow/email.js";
import type { FlowState } from "../../core/flow/machine.js";
import type { SentData } from "../../core/flow/shared.js";
import { fill, format } from "../../core/i18n/index.js";
import { type CodeInput, codeInput } from "../code-input.js";
import { clock, h } from "../dom.js";
import { icon } from "../icons.js";
import {
  type Button,
  actionRow,
  button,
  countdown,
  field,
  form,
  hint,
  paragraph,
  region,
  submitButton,
} from "../ui.js";
import { type StepViewFactory, flowTitle, ownFlow } from "./view.js";

/** Keeps a resend button's label and availability in step with the time before another email may go. */
function cooldown(resend: Button, label: string) {
  resend.element.classList.add("countdown");
  let timer: ReturnType<typeof setTimeout> | undefined;
  const tick = (resendAt: number) => {
    clearTimeout(timer);
    const left = countdown(resendAt, Date.now());
    resend.label(left === "" ? label : `${label} (${left})`);
    resend.unavailable(left !== "");
    if (left !== "") timer = setTimeout(() => tick(resendAt), (resendAt - Date.now()) % 1000 || 1000);
  };
  return { start: tick, stop: () => clearTimeout(timer) };
}

/** The view of a step that waits for an emailed code: the first factor, or a social sign-in's confirmation. */
function codeViewFor(step: typeof codeStep | typeof confirmEmailStep): StepViewFactory {
  return (host, initial) => {
    const { flow, text } = host;
    const first = (initial.data as SentData).flow;
    const length = first.emailChallenge?.codeLength ?? 6;
    const confirming = step === confirmEmailStep;
    const signingIn = first.intent === "sign-in" && !confirming;
    const email = h("strong", { part: "email" });
    const intro = paragraph([], "text", "intro");
    const error = region("alert");
    const sent = region("status");
    const expires = hint("", "hint");
    const submit = submitButton(signingIn ? text.codeSubmit : text.continue);
    const resend = button("link", text.codeResend, () => void flow.send(step, "resend"));
    const timer = cooldown(resend, text.codeResend);
    const leave = confirming
      ? button("link", text.startAgain, () => void flow.send(confirmEmailStep, "restart"))
      : ownFlow(first)
        ? null
        : button("link", text.useAnother, () => void flow.send(codeStep, "change"));
    const password =
      !confirming && first.factors.includes("password")
        ? button("link", text.passwordInstead, () => void flow.send(codeStep, "password"))
        : null;
    let data: SentData | undefined;
    let shown: FlowState["error"] = null;
    let acted: string | null = null;

    const verify = () => {
      const expected = data?.flow.emailChallenge?.codeLength ?? 6;
      if (code.input.value.length === expected) void flow.send(step, "submit", { code: code.input.value });
    };
    const code: CodeInput = codeInput(
      length,
      { id: "code", name: "code", "aria-describedby": "intro hint" },
      (value) => {
        code.invalid(false);
        submit.element.disabled = value.length < length;
        verify();
      },
    );
    const template = confirming
      ? text.confirmIntro
      : ownFlow(first)
        ? text.codeIntroKnown
        : first.emailChallenge?.link
          ? text.codeIntroLink
          : text.codeIntro;
    const element = form(
      verify,
      host.heading(flowTitle(host, first)),
      intro,
      error.element,
      sent.element,
      field("code", text.codeLabel, code.element, expires),
      submit.element,
      host.captcha,
      actionRow(resend.element, password?.element, leave?.element),
    );

    return {
      element,
      update: (state) => {
        const next = state.data as SentData;
        const challenge = next.flow.emailChallenge;
        if (next.flow !== data?.flow) {
          const replaced = data !== undefined;
          email.textContent = next.flow.email;
          intro.replaceChildren(...fill(template, { email }));
          expires.textContent = challenge?.expireTime
            ? format(text.codeExpires, { time: clock(challenge.expireTime, host.locale) })
            : "";
          code.clear();
          sent.set(next.resent ? text.codeResent : "");
          timer.start(next.resendAt);
          if (replaced) code.input.focus();
        }
        data = next;
        submit.busy(state.busy === "submit");
        resend.busy(state.busy === "resend");
        code.input.readOnly = state.busy === "submit";
        if (state.error !== shown) {
          error.set(host.failure(state.error));
          if (state.error && acted === "submit") code.refuse();
          shown = state.error;
        }
        submit.element.disabled = code.input.value.length < (challenge?.codeLength ?? 6);
        acted = state.busy ?? acted;
      },
      focus: () => code.input.focus(),
      destroy: timer.stop,
    };
  };
}

export const codeView = codeViewFor(codeStep);
export const confirmEmailView = codeViewFor(confirmEmailStep);

export const linkView: StepViewFactory = (host, initial) => {
  const { flow, text } = host;
  const first = (initial.data as SentData).flow;
  const email = h("strong", { part: "email" });
  const heading = host.heading(text.linkTitle);
  const expires = hint();
  const error = region("alert");
  const sent = region("status");
  const resend = button("link", text.linkResend, () => void flow.send(linkStep, "resend"));
  const change = ownFlow(first) ? null : button("link", text.useAnother, () => void flow.send(linkStep, "change"));
  const password = first.factors.includes("password")
    ? button("link", text.passwordInstead, () => void flow.send(linkStep, "password"))
    : null;
  const timer = cooldown(resend, text.linkResend);
  const element = h(
    "div",
    { class: "step" },
    icon("envelope"),
    heading,
    paragraph(fill(ownFlow(first) ? text.linkIntroKnown : text.linkIntro, { email })),
    expires,
    error.element,
    sent.element,
    host.captcha,
    actionRow(resend.element, password?.element, change?.element),
  );
  let data: SentData | undefined;
  return {
    element,
    update: (state) => {
      const next = state.data as SentData;
      const expireTime = next.flow.emailChallenge?.expireTime;
      if (next.flow !== data?.flow) {
        email.textContent = next.flow.email;
        expires.textContent = expireTime ? format(text.linkExpires, { time: clock(expireTime, host.locale) }) : "";
        sent.set(next.resent ? text.linkResent : "");
        timer.start(next.resendAt);
      }
      data = next;
      resend.busy(state.busy === "resend");
      error.set(host.failure(state.error));
    },
    focus: () => heading.focus(),
    destroy: timer.stop,
  };
};
