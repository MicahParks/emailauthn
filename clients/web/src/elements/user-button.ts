import { format } from "../core/i18n/index.js";
import { EmailauthnElement, commonAttributes } from "./base.js";
import { h } from "./dom.js";
import { icon } from "./icons.js";
import { button } from "./ui.js";

/**
 * `<emailauthn-user-button>`: the signed-in user's avatar, opening a menu that signs out. Elements in its
 * `menu` slot become menu items above "Sign out"; its `signed-out` slot shows while no one is signed in.
 */
export class EmailauthnUserButtonElement extends EmailauthnElement {
  static readonly observedAttributes = [...commonAttributes, "show-email"];

  private trigger: HTMLButtonElement | null = null;
  private panel: HTMLElement | null = null;
  private items: () => HTMLElement[] = () => [];
  private shown = "";

  protected start(): void {
    this.shown = "";
    this.draw();
  }

  protected sessionChanged(): void {
    this.draw();
  }

  protected restyle(): void {
    this.shown = "";
    this.draw();
  }

  protected override attributeChanged(name: string): void {
    if (name !== "color-scheme") this.restyle();
  }

  protected override teardown(): void {
    super.teardown();
    this.close(false);
  }

  private draw(): void {
    const session = this.session;
    const email = session?.user?.email ?? "";
    const showing = `${session?.status ?? "loading"} ${email}`;
    if (showing === this.shown) return;
    this.shown = showing;
    this.trigger = null;
    this.panel = null;
    if (!session || session.status === "loading") {
      this.root.replaceChildren(h("span", { class: "avatar placeholder", part: "avatar", "aria-hidden": "true" }));
    } else if (session.status === "signed-out") {
      this.root.replaceChildren(h("slot", { name: "signed-out" }));
    } else {
      this.root.replaceChildren(this.menu(email));
    }
  }

  private menu(email: string): HTMLElement {
    const text = this.text;
    const labelled = this.hasAttribute("show-email");
    const trigger = h(
      "button",
      {
        class: labelled ? "trigger labelled" : "trigger",
        part: "trigger",
        type: "button",
        "aria-haspopup": "menu",
        "aria-expanded": "false",
        "aria-controls": "menu",
        "aria-label": email ? format(text.accountMenuFor, { email }) : text.accountMenu,
        onclick: () => (this.panel?.hidden ? this.open(0) : this.close(true)),
        onkeydown: (event: KeyboardEvent) => {
          if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
          event.preventDefault();
          this.open(event.key === "ArrowDown" ? 0 : -1);
        },
      },
      h("span", { class: "avatar", part: "avatar", "aria-hidden": "true", "data-initial": email.slice(0, 1) || "?" }),
      labelled && h("span", { class: "ellipsis small", part: "email" }, email),
      labelled && icon("chevron-down"),
    );
    const slot = h("slot", { name: "menu" });
    const signOut = button("link", text.signOut, () => void this.signOut(signOut), {
      role: "menuitem",
      tabindex: "-1",
    });
    signOut.element.className = "item";
    signOut.element.setAttribute("part", "menu-item sign-out");
    signOut.element.prepend(icon("right-from-bracket"));
    const adopt = () => {
      for (const item of slot.assignedElements()) {
        if (!item.hasAttribute("role")) item.setAttribute("role", "menuitem");
        item.setAttribute("tabindex", "-1");
      }
    };
    slot.addEventListener("slotchange", adopt);
    const menu = h(
      "div",
      {
        role: "menu",
        id: "menu",
        "aria-label": text.accountMenu,
        onkeydown: (event: KeyboardEvent) => this.navigate(event),
        onclick: (event: MouseEvent) => {
          if (event.target !== signOut.element && !signOut.element.contains(event.target as Node)) this.close(false);
        },
      },
      slot,
      signOut.element,
    );
    const panel = h(
      "div",
      { class: "popover", part: "menu", hidden: true },
      email !== "" && h("p", { class: "popover-header ellipsis quiet", part: "menu-header" }, email),
      menu,
    );
    this.trigger = trigger;
    this.panel = panel;
    this.items = () => [...(slot.assignedElements() as HTMLElement[]), signOut.element];
    return h("div", { class: "anchor" }, trigger, panel);
  }

  private open(focus: number): void {
    if (!this.panel || !this.trigger) return;
    if (this.panel.hidden) {
      this.panel.hidden = false;
      this.trigger.setAttribute("aria-expanded", "true");
      document.addEventListener("pointerdown", this.outside, true);
      this.addEventListener("focusout", this.left);
    }
    this.items().at(focus)?.focus();
  }

  private close(refocus: boolean): void {
    document.removeEventListener("pointerdown", this.outside, true);
    this.removeEventListener("focusout", this.left);
    if (!this.panel || !this.trigger || this.panel.hidden) return;
    this.panel.hidden = true;
    this.trigger.setAttribute("aria-expanded", "false");
    if (refocus) this.trigger.focus();
  }

  private readonly outside = (event: Event): void => {
    if (!event.composedPath().includes(this)) this.close(false);
  };

  private readonly left = (event: FocusEvent): void => {
    const next = event.relatedTarget;
    if (!(next instanceof Node) || !(this.contains(next) || this.root.contains(next))) this.close(false);
  };

  private navigate(event: KeyboardEvent): void {
    const items = this.items();
    const at = items.findIndex((item) => item === event.target || item.contains(event.target as Node));
    const to: Record<string, number> = {
      ArrowDown: (at + 1) % items.length,
      ArrowUp: (at - 1 + items.length) % items.length,
      Home: 0,
      End: items.length - 1,
    };
    if (event.key === "Escape") {
      event.preventDefault();
      this.close(true);
    } else if (event.key in to) {
      event.preventDefault();
      items[to[event.key]!]?.focus();
    }
  }

  private async signOut(item: ReturnType<typeof button>): Promise<void> {
    const session = this.resolved?.session;
    if (!session) return;
    item.busy(true);
    try {
      await session.signOut();
    } catch (error) {
      item.busy(false);
      console.error(`<${this.localName}>: sign-out failed`, error);
      return;
    }
    this.emit("emailauthn-sign-out", null);
    this.follow("after-sign-out-url");
  }
}
