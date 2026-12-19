import {
  type ApprovalData,
  type ConfirmApprovalData,
  type DecidedData,
  type LandingData,
  type LinkFailure,
  approvalStep,
  confirmApprovalStep,
  decidedStep,
  landingStep,
} from "../../core/flow/email.js";
import { type StringKey, format } from "../../core/i18n/index.js";
import { clock, device, h } from "../dom.js";
import { type IconName, icon } from "../icons.js";
import { type Button, announcement, button, hint, paragraph, region, working } from "../ui.js";
import type { StepViewFactory } from "./view.js";

const linkFailures: Record<LinkFailure, { icon: IconName; title: StringKey; text: StringKey }> = {
  invalid: { icon: "triangle-exclamation", title: "linkInvalidTitle", text: "linkInvalidText" },
  expired: { icon: "clock", title: "linkExpiredTitle", text: "linkExpiredText" },
  used: { icon: "circle-check", title: "linkUsedTitle", text: "linkUsedText" },
};

export const landingView: StepViewFactory = (host) => {
  const { flow, text } = host;
  const element = h("div", { class: "step" });
  let shown = "";
  let heading: HTMLElement | undefined;
  let retry: Button | undefined;
  return {
    element,
    update: (state) => {
      const { failure } = state.data as LandingData;
      const showing = failure ?? state.error?.message ?? (state.busy === "enter" ? "working" : shown);
      retry?.busy(state.busy === "retry");
      if (showing === shown) return;
      const within = element.matches(":focus-within");
      shown = showing;
      heading = undefined;
      retry = undefined;
      if (showing === "working") {
        element.replaceChildren(working(text.landingWorking));
        return;
      }
      const notice = failure
        ? linkFailures[failure]
        : { icon: "triangle-exclamation" as const, title: "linkFailedTitle" as const, text: showing as StringKey };
      heading = host.heading(text[notice.title]);
      const restart = button(
        failure ? "primary" : "outline",
        text.startAgain,
        () => void flow.send(landingStep, "restart"),
      );
      if (!failure) retry = button("primary", text.tryAgain, () => void flow.send(landingStep, "retry"));
      element.replaceChildren(
        icon(notice.icon),
        announcement("alert", heading, text[notice.text]),
        ...(retry ? [retry.element] : []),
        ...(host.restartable ? [restart.element] : []),
      );
      if (within) heading.focus();
    },
    focus: () => heading?.focus(),
  };
};

export const approvalView: StepViewFactory = (host) => {
  const { flow, text } = host;
  const element = h("div", { class: "step" });
  const error = region("alert");
  let heading: HTMLElement | undefined;
  let approve: Button | undefined;
  let deny: Button | undefined;
  return {
    element,
    update: (state) => {
      const { approval } = state.data as ApprovalData;
      if (!heading) {
        if (approval.approvable) {
          heading = host.heading(text.approvalTitle);
          approve = button("primary", text.approve, () => void flow.send(approvalStep, "approve"));
          deny = button("outline", text.deny, () => void flow.send(approvalStep, "deny"));
          const facts = [
            device(approval.userAgent),
            approval.ipAddress,
            approval.createTime ? clock(approval.createTime, host.locale) : "",
          ];
          element.append(
            icon("triangle-exclamation"),
            heading,
            paragraph(text.approvalIntro),
            h("ul", { class: "facts", part: "facts" }, ...facts.filter(Boolean).map((fact) => h("li", {}, fact))),
            hint(text.approvalWarning),
            error.element,
            h("div", { class: "buttons", part: "actions" }, deny.element, approve.element),
          );
        } else {
          heading = host.heading(text.approvalHereTitle);
          const restart = button("link", text.startAgain, () => void flow.send(approvalStep, "restart"));
          element.append(icon("envelope"), heading, paragraph(text.approvalHereText, "quiet"));
          if (host.restartable) element.append(restart.element);
        }
      }
      approve?.busy(state.busy === "approve");
      deny?.busy(state.busy === "deny");
      error.set(host.failure(state.error));
    },
    focus: () => heading?.focus(),
  };
};

export const confirmApprovalView: StepViewFactory = (host, initial) => {
  const { flow, text } = host;
  const { email } = (initial.data as ConfirmApprovalData).flow;
  const heading = host.heading(format(text.confirmApprovalTitle, { email }));
  const error = region("alert");
  const proceed = button("primary", text.continue, () => void flow.send(confirmApprovalStep, "continue"));
  const restart = button("link", text.startAgain, () => void flow.send(confirmApprovalStep, "restart"));
  return {
    element: h(
      "div",
      { class: "step" },
      icon("circle-user"),
      heading,
      paragraph(text.confirmApprovalText, "quiet"),
      error.element,
      proceed.element,
      restart.element,
    ),
    update: (state) => {
      proceed.busy(state.busy === "continue");
      error.set(host.failure(state.error));
    },
    focus: () => heading.focus(),
  };
};

export const decidedView: StepViewFactory = (host) => {
  const { flow, text } = host;
  const element = h("div", { class: "step" });
  let heading: HTMLElement | undefined;
  return {
    element,
    update: (state) => {
      if (heading) return;
      const approved = (state.data as DecidedData).decision === "approve";
      heading = host.heading(approved ? text.approvedTitle : text.deniedTitle);
      element.append(
        icon(approved ? "circle-check" : "triangle-exclamation"),
        announcement("status", heading, approved ? text.approvedText : text.deniedText),
        ...(approved || !host.restartable
          ? []
          : [button("outline", text.startAgain, () => void flow.send(decidedStep, "restart")).element]),
      );
    },
    focus: () => heading?.focus(),
  };
};
