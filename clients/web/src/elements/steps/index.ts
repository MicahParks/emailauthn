import { stoppedStep } from "../../core/flow/index.js";
import type { DoneData } from "../../core/flow/shared.js";
import { fill } from "../../core/i18n/index.js";
import { h } from "../dom.js";
import { icon } from "../icons.js";
import { announcement, button, paragraph, region, working } from "../ui.js";
import { emailView } from "./email.js";
import { enrollView, recoveryCodesView, socialView } from "./enroll.js";
import { chooseView, newPasswordView, passwordView, secondFactorView } from "./factors.js";
import { approvalView, confirmApprovalView, decidedView, landingView } from "./landing.js";
import { codeView, confirmEmailView, linkView } from "./sent.js";
import type { StepViewFactory } from "./view.js";

const doneView: StepViewFactory = (host) => {
  const heading = host.heading(host.text.doneTitle);
  const email = h("strong", { part: "email" });
  const text = paragraph([], "quiet");
  return {
    element: h("div", { class: "step" }, icon("circle-check"), heading, text),
    update: (state) => {
      const { user } = (state.data as DoneData).completion;
      email.textContent = user.email;
      text.replaceChildren(...(user.email ? fill(host.text.doneText, { email }) : []));
    },
    focus: () => heading.focus(),
  };
};

const stoppedView: StepViewFactory = (host) => {
  const { flow, text } = host;
  const heading = host.heading(text.stoppedTitle);
  const error = region("alert");
  const notice = h(
    "div",
    { class: "step" },
    icon("triangle-exclamation"),
    announcement("alert", heading, text.stoppedText),
    error.element,
    ...(host.restartable
      ? [button("outline", text.startAgain, () => void flow.send(stoppedStep, "restart")).element]
      : []),
  );
  const busy = working(text.loading);
  const element = h("div", {}, busy, notice);
  return {
    element,
    update: (state) => {
      busy.hidden = state.busy !== "enter";
      notice.hidden = state.busy === "enter";
      error.set(host.failure(state.error));
    },
    focus: () => heading.focus(),
  };
};

/** The view of every step, by the step's id. A sign-in method adds its steps' views here. */
export const views: Readonly<Record<string, StepViewFactory>> = {
  email: emailView,
  code: codeView,
  link: linkView,
  "confirm-email": confirmEmailView,
  password: passwordView,
  choose: chooseView,
  "new-password": newPasswordView,
  "second-factor": secondFactorView,
  enroll: enrollView,
  "recovery-codes": recoveryCodesView,
  social: socialView,
  landing: landingView,
  approval: approvalView,
  "confirm-approval": confirmApprovalView,
  decided: decidedView,
  stopped: stoppedView,
  done: doneView,
};
