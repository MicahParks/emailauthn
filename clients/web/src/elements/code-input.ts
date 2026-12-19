import { h } from "./dom.js";

export interface CodeInput {
  readonly element: HTMLElement;
  readonly input: HTMLInputElement;
  clear(): void;
  invalid(invalid: boolean): void;
  /** Clears a code the server refused, marks the field invalid, and puts the focus back in it. */
  refuse(): void;
}

/**
 * One text field drawn as a row of boxes. A single input, so a paste, the keyboard's one-time-code
 * suggestion, and a screen reader all meet one field; anything that is not a digit is dropped.
 */
export function codeInput(
  length: number,
  attributes: Record<string, string>,
  onChange: (code: string) => void,
): CodeInput {
  const input = h("input", {
    part: "code-input",
    type: "text",
    inputmode: "numeric",
    pattern: "[0-9]*",
    autocomplete: "one-time-code",
    autocapitalize: "off",
    autocorrect: "off",
    spellcheck: "false",
    ...attributes,
  });
  const slots = Array.from({ length }, () => h("span", { class: "slot", part: "code-slot" }));
  const element = h(
    "div",
    { class: "code", part: "code" },
    h("div", { class: "slots", "aria-hidden": "true" }, ...slots),
    input,
  );
  element.style.setProperty("--_n", String(length));

  const draw = () => {
    const active = Math.min(input.value.length, length - 1);
    slots.forEach((slot, index) => {
      const digit = input.value[index] ?? "";
      slot.toggleAttribute("data-active", index === active);
      slot.replaceChildren(digit === "" && index === active ? h("span", { class: "caret" }) : digit);
    });
  };
  const caretToEnd = () => input.setSelectionRange(input.value.length, input.value.length);
  input.addEventListener("input", () => {
    const code = input.value.replace(/\D/g, "").slice(0, length);
    input.value = code;
    draw();
    onChange(code);
  });
  for (const type of ["focus", "click", "select"]) input.addEventListener(type, caretToEnd);
  input.addEventListener("keydown", (event) => {
    if (["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)) event.preventDefault();
  });
  draw();

  const clear = () => {
    input.value = "";
    draw();
  };
  const invalid = (invalid: boolean) => {
    element.toggleAttribute("data-invalid", invalid);
    input.setAttribute("aria-invalid", String(invalid));
  };
  return {
    element,
    input,
    clear,
    invalid,
    refuse: () => {
      clear();
      invalid(true);
      input.focus();
    },
  };
}
