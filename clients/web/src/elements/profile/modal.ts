import type { Strings } from "../../core/i18n/index.js";
import { h } from "../dom.js";
import { recoveryCodes } from "../enrollment.js";
import { button, paragraph } from "../ui.js";

/**
 * The profile's dialog: one modal `<dialog>` for what interrupts a change, a flow to prove who the user
 * is or recovery codes to save. The browser keeps focus inside it and gives it back when it closes.
 */
export class Modal {
  readonly body = h("div", { class: "sheet", part: "dialog-card" });
  readonly element = h("dialog", { class: "dialog", part: "dialog", "aria-labelledby": "dialog-title" }, this.body);
  private end: (() => void) | null = null;
  private escapable = false;

  constructor() {
    this.element.addEventListener("cancel", (event) => {
      event.preventDefault();
      if (this.escapable) this.end?.();
    });
    // A browser closes a dialog on a second Escape whatever the first was told: what is shown stays shown.
    this.element.addEventListener("close", () => {
      if (this.body.hasChildNodes() && !this.element.open) this.element.showModal();
    });
  }

  /** Ends what the dialog shows, and takes `end` for what it shows next; Escape runs it when `escapable`. */
  begin(end: () => void, escapable: boolean): void {
    this.dismiss();
    this.end = end;
    this.escapable = escapable;
  }

  show(...content: (Node | string)[]): void {
    this.body.replaceChildren(...content);
    if (!this.element.open) this.element.showModal();
  }

  /** Ends what the dialog shows, as when the user signs out under it. */
  dismiss(): void {
    this.end?.();
  }

  close(): void {
    this.end = null;
    this.escapable = false;
    this.body.replaceChildren();
    if (this.element.open) this.element.close();
  }

  heading(title: string): HTMLHeadingElement {
    return h("h2", { class: "title", part: "title", tabindex: "-1", id: "dialog-title" }, title);
  }

  /** Shows recovery codes until the user says they are saved: Escape does not close what is shown once. */
  showCodes(text: Strings, codes: readonly string[]): Promise<void> {
    return new Promise((resolve) => {
      const close = () => {
        this.close();
        resolve();
      };
      const heading = this.heading(text.recoveryCodesTitle);
      this.begin(close, false);
      this.show(
        h(
          "div",
          { class: "step" },
          heading,
          paragraph(text.recoveryCodesIntro),
          recoveryCodes(text, codes),
          button("primary", text.recoveryCodesDone, close).element,
        ),
      );
      heading.focus();
    });
  }
}
