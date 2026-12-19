import type { ProjectConfig } from "../core/config.js";
import type { FlowError } from "../core/flow/machine.js";
import { type Strings, format } from "../core/i18n/index.js";
import { type Child, h } from "./dom.js";
import { type IconName, icon } from "./icons.js";

export interface Button {
  readonly element: HTMLButtonElement;
  /** Shows the spinner and refuses clicks; the button keeps its focus. */
  busy(busy: boolean): void;
  /** Refuses clicks without leaving the tab order, so focus is never lost to a disabled button. */
  unavailable(unavailable: boolean): void;
  label(text: string): void;
}

export function button(
  kind: "primary" | "outline" | "link",
  text: string,
  onClick?: () => void,
  attributes: Record<string, string> = {},
): Button {
  const label = h("span", {}, text);
  const spinner = h("span", { class: "spinner", "aria-hidden": "true", hidden: true });
  const element = h(
    "button",
    { class: `button ${kind}`, part: `button button-${kind}`, type: "button", ...attributes },
    spinner,
    label,
  );
  let busy = false;
  let unavailable = false;
  const sync = () => {
    spinner.hidden = !busy;
    element.toggleAttribute("data-busy", busy);
    if (busy || unavailable) element.setAttribute("aria-disabled", "true");
    else element.removeAttribute("aria-disabled");
  };
  element.addEventListener("click", (event) => {
    if (busy || unavailable) event.preventDefault();
    else onClick?.();
  });
  return {
    element,
    busy: (value) => {
      busy = value;
      sync();
    },
    unavailable: (value) => {
      unavailable = value;
      sync();
    },
    label: (value) => {
      label.textContent = value;
    },
  };
}

/** A form's primary button; `fit` sizes it to its label in place of the form's width. */
export function submitButton(text: string, fit = false): Button {
  return button("primary", text, undefined, fit ? { type: "submit", class: "button primary fit" } : { type: "submit" });
}

/** A form that leaves checking to `submit`, which Enter and the submit button run. */
export function form(submit: () => void, ...children: Child[]): HTMLFormElement {
  return h(
    "form",
    {
      part: "form",
      novalidate: true,
      onsubmit: (event: SubmitEvent) => {
        event.preventDefault();
        submit();
      },
    },
    ...children,
  );
}

/** A labelled control: the label names the control with the id, and what follows it sits under the label. */
export function field(id: string, label: string, ...controls: Child[]): HTMLDivElement {
  return h("div", { class: "field", part: "field" }, h("label", { for: id, part: "label" }, label), ...controls);
}

export function textInput(id: string, attributes: Record<string, string | boolean | undefined>): HTMLInputElement {
  return h("input", { class: "input", part: "input", id, name: id, required: true, ...attributes });
}

export function paragraph(
  content: Child | readonly Child[],
  kind: "text" | "quiet" = "text",
  id?: string,
): HTMLParagraphElement {
  return h("p", { class: kind === "quiet" ? "text quiet" : "text", part: "text", id }, ...[content].flat());
}

export function hint(content = "", id?: string): HTMLParagraphElement {
  return h("p", { class: "small quiet", part: "hint", id }, content);
}

export function actionRow(...children: Child[]): HTMLDivElement {
  return h("div", { class: "row", part: "actions" }, ...children);
}

export interface Region {
  readonly element: HTMLElement;
  /** Shows the text, or nothing for "". */
  set(text: string): void;
}

/**
 * A live region that is in the page before it has anything to say, so assistive technology announces what
 * arrives: a failure at once, as an `alert`, and an outcome when the user is idle, as a `status`.
 */
export function region(role: "alert" | "status"): Region {
  const [kind, part] = role === "alert" ? (["danger", "error"] as const) : (["success", "notice"] as const);
  const element = h("div", { role });
  let shown = "";
  return {
    element,
    set: (text) => {
      if (text === shown) return;
      shown = text;
      element.replaceChildren(...(text === "" ? [] : [h("p", { class: `message ${kind}`, part }, text)]));
    },
  };
}

/** A heading and its line, announced together, for a step that only says how things ended. */
export function announcement(role: "alert" | "status", heading: HTMLElement, line: string): HTMLDivElement {
  return h("div", { role, class: "step" }, heading, paragraph(line, "quiet"));
}

export function working(text: string): HTMLElement {
  return h(
    "p",
    { class: "working", role: "status", part: "working" },
    h("span", { class: "spinner", "aria-hidden": "true" }),
    text,
  );
}

/** `m:ss` until `at`, or "" once it has passed. */
export function countdown(at: number, now: number): string {
  const seconds = Math.ceil((at - now) / 1000);
  return seconds <= 0 ? "" : `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

/** A failure in the user's words, with the numbers its string takes from the project's password rules. */
export function failureText(text: Strings, config: ProjectConfig, error: FlowError | null): string {
  if (!error) return "";
  return format(text[error.message], {
    min: String(config.password?.minLength || 8),
    max: String(config.password?.maxLength || 128),
  });
}

/** One of several ways on: a full-width outline button, its mark pinned at the start and its label centered. */
export function wayButton(text: string, onClick: () => void, mark: Node): Button {
  const way = button("outline", text, onClick, { class: "button outline wide way" });
  way.element.prepend(mark);
  return way;
}

export function divider(text: string): HTMLElement {
  return h("div", { class: "divider", part: "divider" }, h("span", {}, text));
}

export interface PasswordField {
  readonly element: HTMLElement;
  readonly input: HTMLInputElement;
  invalid(invalid: boolean): void;
}

/** A password field with a button that shows what was typed. */
export function passwordField(
  text: Strings,
  options: { id: string; label: string; autocomplete: "current-password" | "new-password"; hint?: string },
): PasswordField {
  const { id } = options;
  const input = textInput(id, {
    type: "password",
    autocomplete: options.autocomplete,
    autocapitalize: "none",
    spellcheck: "false",
    "aria-describedby": options.hint ? `${id}-hint` : undefined,
  });
  const draw = (name: IconName, label: string) => {
    reveal.replaceChildren(icon(name));
    reveal.setAttribute("aria-label", label);
  };
  const reveal = h("button", {
    class: "reveal",
    part: "reveal",
    type: "button",
    "aria-controls": id,
    onclick: () => {
      const hidden = input.type === "password";
      input.type = hidden ? "text" : "password";
      draw(hidden ? "eye-slash" : "eye", hidden ? text.passwordHide : text.passwordShow);
    },
  });
  draw("eye", text.passwordShow);
  return {
    element: field(
      id,
      options.label,
      h("div", { class: "revealed" }, input, reveal),
      options.hint ? hint(options.hint, `${id}-hint`) : null,
    ),
    input,
    invalid: (invalid) => input.setAttribute("aria-invalid", String(invalid)),
  };
}

/** The field for a new password, with the project's least length under it. */
export function newPasswordField(text: Strings, config: ProjectConfig): PasswordField {
  return passwordField(text, {
    id: "new-password",
    label: text.newPasswordLabel,
    autocomplete: "new-password",
    hint: format(text.passwordHint, { min: String(config.password?.minLength || 8) }),
  });
}

/** The address a password belongs to, where a password manager looks for it and no one else does. */
export function usernameField(email: string): HTMLInputElement {
  return h("input", {
    class: "unseen",
    type: "email",
    name: "username",
    autocomplete: "username",
    value: email,
    readonly: true,
    tabindex: "-1",
    "aria-hidden": "true",
  });
}
