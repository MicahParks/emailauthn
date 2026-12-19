import { type Emailauthn, createEmailauthn, defaultClient, onDefaultClient } from "../core/client.js";
import { type Strings, defaultLocale, resolveLocale, stringsFor } from "../core/i18n/index.js";
import type { SessionState } from "../core/session.js";
import { navigable } from "./dom.js";
import { adoptStyles } from "./styles.js";

// A server render imports this module where no HTMLElement exists; nothing there constructs an element.
const Base = (globalThis.HTMLElement ?? class {}) as typeof HTMLElement;

export const commonAttributes = ["base-url", "publishable-key", "locale", "color-scheme"];

/**
 * What the elements share: the shadow root and its stylesheet, the client they act for, the session they
 * follow, and the strings they speak.
 */
export abstract class EmailauthnElement extends Base {
  protected readonly root: ShadowRoot;
  /** The client in use; null until one is given or configured. */
  protected resolved: Emailauthn | null = null;
  private given: Emailauthn | null = null;
  private overrides: Partial<Strings> = {};
  private teardowns: (() => void)[] = [];

  constructor() {
    super();
    this.root = this.attachShadow({ mode: "open" });
    adoptStyles(this.root);
  }

  /** The client to act for; otherwise the `base-url` and `publishable-key` attributes, then `configure()`'s. */
  get client(): Emailauthn | null {
    return this.given;
  }

  set client(client: Emailauthn | null) {
    if (client === this.given) return;
    this.given = client;
    if (this.isConnected) this.connect();
  }

  /** Strings that replace the locale's own, by key. */
  get strings(): Partial<Strings> {
    return this.overrides;
  }

  set strings(strings: Partial<Strings> | null | undefined) {
    this.overrides = strings ?? {};
    if (this.isConnected) this.restyle();
  }

  connectedCallback(): void {
    this.connect();
  }

  disconnectedCallback(): void {
    this.teardown();
  }

  attributeChangedCallback(name: string, before: string | null, after: string | null): void {
    if (before === after || !this.isConnected) return;
    if (name === "base-url" || name === "publishable-key") this.connect();
    else this.attributeChanged(name);
  }

  /** The BCP 47 tag the element speaks: its `locale`, else the page's `lang` around it, else the browser's. */
  protected get spokenLocale(): string {
    const tag = this.getAttribute("locale") || this.closest("[lang]")?.getAttribute("lang") || navigator.language;
    return resolveLocale(tag || defaultLocale);
  }

  protected get text(): Strings {
    return stringsFor(this.spokenLocale, this.overrides);
  }

  protected get session(): SessionState | null {
    return this.resolved?.session.getState() ?? null;
  }

  /** Runs when the element connects or its client changes. */
  protected abstract start(): void;
  /** Runs when the session's state changes. */
  protected abstract sessionChanged(): void;
  /** Runs when the strings or the locale change. */
  protected abstract restyle(): void;

  protected attributeChanged(name: string): void {
    if (name === "locale") this.restyle();
  }

  protected teardown(): void {
    for (const undo of this.teardowns.splice(0)) undo();
  }

  /** The color scheme the element shows in: its `color-scheme`, else the system's. */
  protected scheme(): "light" | "dark" {
    const scheme = this.getAttribute("color-scheme");
    if (scheme === "light" || scheme === "dark") return scheme;
    return matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }

  /** Registers what `teardown` undoes. */
  protected until(undo: () => void): void {
    this.teardowns.push(undo);
  }

  protected emit<Detail>(type: string, detail: Detail): void {
    this.dispatchEvent(new CustomEvent(type, { detail, bubbles: true, composed: true }));
  }

  /** Whether the element can do nothing without a client. */
  protected get needsClient(): boolean {
    return true;
  }

  /** Sends the page to the URL an attribute names, when it is an http or https one and not the page itself. */
  protected follow(attribute: string): void {
    const url = this.getAttribute(attribute);
    if (url && navigable(url) && new URL(url, location.href).href !== location.href) location.assign(url);
  }

  private connect(): void {
    this.teardown();
    this.resolved = this.resolve();
    if (this.resolved) {
      this.until(this.resolved.session.subscribe(() => this.sessionChanged()));
    } else {
      this.until(onDefaultClient(() => this.connect()));
      const warning = setTimeout(() => {
        if (!this.needsClient) return;
        console.error(
          `<${this.localName}> has no client: set base-url and publishable-key on it, or call configure().`,
        );
      }, 1000);
      this.until(() => clearTimeout(warning));
    }
    this.start();
  }

  private resolve(): Emailauthn | null {
    if (this.given) return this.given;
    const baseUrl = this.getAttribute("base-url");
    const publishableKey = this.getAttribute("publishable-key");
    return baseUrl && publishableKey ? createEmailauthn({ baseUrl, publishableKey }) : defaultClient();
  }
}
