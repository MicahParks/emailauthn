import type { Strings } from "../../core/i18n/index.js";
import { timestampMs } from "../../core/wire.js";
import { type Child, day, h } from "../dom.js";
import { type Button, button, field, form, submitButton, textInput } from "../ui.js";
import type { ProfileContext, ProfileSection } from "./context.js";

/** A section that lists what it loads: `render` reads the list as what `load` answered. */
export function listed<Loaded>(
  section: Omit<ProfileSection, "load" | "render"> & {
    load(context: Pick<ProfileContext, "account">): Promise<Loaded>;
    render(context: ProfileContext, loaded: Loaded): Child[];
  },
): ProfileSection {
  return { ...section, render: (context, loaded) => section.render(context, loaded as Loaded) };
}

export function badge(text: string, kind: "good" | "plain" = "plain"): HTMLElement {
  return h("span", { class: kind === "good" ? "badge" : "badge plain", part: "badge" }, text);
}

/** What a section says it has, with what can be done about it at the line's end. */
export function line(text: string, control: Child): HTMLElement {
  return h("div", { class: "split" }, h("span", { class: "text" }, text), control);
}

/** One entry of a section's list: what it is, a quiet line about it, and what can be done with it. */
export function entry(main: Child[], about: string, actions: Child[]): HTMLLIElement {
  const offered = actions.filter(Boolean);
  return h(
    "li",
    // One action sits beside what it acts on; several go under it, so every entry of a list reads the same.
    { class: offered.length > 1 ? "entry stacked" : "entry", part: "entry" },
    h(
      "div",
      { class: "about" },
      h("div", { class: "named" }, ...main),
      about !== "" && h("span", { class: "small quiet" }, about),
    ),
    offered.length > 0 && h("div", { class: "row", part: "actions" }, ...offered),
  );
}

/** A button that runs a call and is busy until it answers; `subject` tells one row's button from the next row's. */
export function action(
  label: string,
  subject: string,
  run: () => Promise<unknown>,
  kind: "link" | "outline" | "primary" = "link",
): Button {
  const control = button(
    kind,
    label,
    () => {
      control.busy(true);
      void run().finally(() => control.busy(false));
    },
    subject === "" ? {} : { "aria-label": `${label}: ${subject}` },
  );
  return control;
}

/** A button that takes something away, asked twice: the first press offers Confirm and Cancel in its place. */
export function removal(text: Strings, label: string, subject: string, run: () => Promise<unknown>): HTMLElement {
  const place = h("span", { class: "row" });
  const ask = button(
    "link",
    label,
    () => {
      place.classList.add("asking");
      place.replaceChildren(yes.element, no.element);
      yes.element.focus();
    },
    { "aria-label": `${label}: ${subject}` },
  );
  const yes = action(text.confirm, `${label} ${subject}`, run);
  yes.element.classList.add("danger");
  const no = button("link", text.cancel, () => {
    place.classList.remove("asking");
    place.replaceChildren(ask.element);
    ask.element.focus();
  });
  place.append(ask.element);
  return place;
}

export function formActions(...children: Child[]): HTMLElement {
  return h("div", { class: "row start", part: "actions" }, ...children);
}

/** A form that opens in place of the button that asks for it, and closes back to it. */
export function disclosed(
  text: Strings,
  open: { label: string; subject?: string; kind?: "link" | "outline" },
  submit: string,
  fields: (close: () => void) => { content: Child[]; focus: HTMLElement; send(): Promise<unknown> },
): HTMLElement {
  const place = h("div", { class: "step" });
  const opener = button(
    open.kind ?? "outline",
    open.label,
    () => {
      const built = fields(close);
      const save = submitButton(submit, true);
      place.classList.add("asking");
      place.replaceChildren(
        form(
          () => {
            save.busy(true);
            void built.send().finally(() => save.busy(false));
          },
          ...built.content,
          formActions(save.element, button("link", text.cancel, close).element),
        ),
      );
      built.focus.focus();
    },
    open.subject ? { "aria-label": `${open.label}: ${open.subject}` } : {},
  );
  const close = () => {
    place.classList.remove("asking");
    place.replaceChildren(opener.element);
    opener.element.focus();
  };
  place.append(opener.element);
  return place;
}

export function inputField(id: string, label: string, attributes: Record<string, string>) {
  const input = textInput(id, attributes);
  return { input, element: field(id, label, input) };
}

/** A timestamp's day in the locale, or "" for none. */
export function when(value: string | undefined, locale: string): string {
  const ms = timestampMs(value);
  return ms === null ? "" : day(ms, locale);
}
