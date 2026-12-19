import type { CaptchaConfig, CaptchaProvider } from "../core/config.js";
import { EmailauthnError } from "../core/errors.js";
import { h } from "./dom.js";

interface Widget {
  render(container: HTMLElement, options: Record<string, unknown>): unknown;
  reset(id?: unknown): void;
}

const providers: Record<CaptchaProvider, { src: string; global: string; locale: string }> = {
  turnstile: {
    src: "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit",
    global: "turnstile",
    locale: "language",
  },
  hcaptcha: { src: "https://js.hcaptcha.com/1/api.js?render=explicit", global: "hcaptcha", locale: "hl" },
  recaptcha: { src: "https://www.google.com/recaptcha/api.js?render=explicit", global: "grecaptcha", locale: "hl" },
};

const loading = new Map<CaptchaProvider, Promise<Widget>>();

function failed(message: string): EmailauthnError {
  return new EmailauthnError({ code: "unavailable", reason: "CAPTCHA_FAILED", message });
}

function load(provider: CaptchaProvider): Promise<Widget> {
  let pending = loading.get(provider);
  if (pending) return pending;
  const { src, global } = providers[provider];
  pending = new Promise<Widget>((resolve, reject) => {
    const ready = (tries: number) => {
      const widget = (globalThis as unknown as Record<string, Widget | undefined>)[global];
      if (typeof widget?.render === "function") resolve(widget);
      else if (tries > 0) setTimeout(() => ready(tries - 1), 50);
      else reject(failed(`${global} did not load from ${src}`));
    };
    const script = h("script", { src, async: true });
    script.addEventListener("load", () => ready(100));
    script.addEventListener("error", () => {
      script.remove();
      reject(failed(`${src} could not be loaded`));
    });
    document.head.append(script);
  });
  pending.catch(() => loading.delete(provider));
  loading.set(provider, pending);
  return pending;
}

/**
 * The project's CAPTCHA widget. It renders into a child of the host, slotted back into the shadow tree,
 * because the providers' scripts do not work inside a shadow root. The child is the host's own
 * `slot="captcha"` element when the page gave it one, as a framework that owns the host's children must.
 */
class Captcha {
  private readonly host: HTMLElement;
  private readonly onWaiting: (waiting: boolean) => void;
  private container: HTMLElement | null = null;
  private given = false;
  private shown: Promise<void> | null = null;
  private widget: Widget | null = null;
  private id: unknown;
  private token = "";
  private waiting: ((token: string) => void) | null = null;

  constructor(host: HTMLElement, onWaiting: (waiting: boolean) => void) {
    this.host = host;
    this.onWaiting = onWaiting;
  }

  /**
   * Renders the widget, so a provider that needs no click has a token ready when the user submits. One that
   * could not be rendered is taken away, and the next call tries again.
   */
  show(config: CaptchaConfig, theme: "light" | "dark", locale: string): Promise<void> {
    if (this.shown) return this.shown;
    const given = this.host.querySelector<HTMLElement>(":scope > [slot=captcha]");
    this.given = given !== null;
    const container = given ?? h("div", { slot: "captcha" });
    this.container = container;
    if (!given) this.host.append(container);
    const current = () => this.shown === shown;
    const shown = load(config.provider).then((widget) => {
      if (!current()) return;
      this.widget = widget;
      try {
        this.id = widget.render(container, {
          sitekey: config.siteKey,
          theme,
          [providers[config.provider].locale]: locale,
          callback: (token: string) => this.accept(token),
          "expired-callback": () => {
            this.token = "";
          },
        });
      } catch (error) {
        throw failed(`the widget could not be rendered: ${String(error)}`);
      }
    });
    this.shown = shown;
    shown.catch(() => {
      if (current()) this.remove();
    });
    return shown;
  }

  get placed(): boolean {
    return this.container !== null;
  }

  /** A token no call has used yet; waits for the user to pass the widget when none is ready. */
  async take(config: CaptchaConfig, theme: "light" | "dark", locale: string): Promise<string> {
    await this.show(config, theme, locale);
    if (this.token === "") {
      this.onWaiting(true);
      await new Promise<string>((resolve) => {
        this.waiting = resolve;
      });
      this.onWaiting(false);
    }
    const token = this.token;
    this.token = "";
    queueMicrotask(() => this.widget?.reset(this.id));
    return token;
  }

  remove(): void {
    if (this.given) this.container?.replaceChildren();
    else this.container?.remove();
    this.container = null;
    this.shown = null;
    this.widget = null;
    this.token = "";
    this.waiting = null;
  }

  private accept(token: string): void {
    this.token = token;
    this.waiting?.(token);
    this.waiting = null;
  }
}

/** How the element shows the widget, read each time it is drawn: the line that asks for it, the scheme, the locale. */
interface CaptchaLook {
  prompt: string;
  theme: "light" | "dark";
  locale: string;
}

/**
 * The widget's place in an element's shadow tree: the slot the widget shows through and the line that asks
 * the user to pass it, out of sight until the widget is first asked for.
 */
export class CaptchaBox {
  private readonly prompt = h("p", { class: "small quiet", role: "status" });
  readonly element = h(
    "div",
    { class: "captcha", part: "captcha", hidden: true },
    h("slot", { name: "captcha" }),
    this.prompt,
  );
  private readonly captcha: Captcha;
  private readonly look: () => CaptchaLook;

  constructor(host: HTMLElement, look: () => CaptchaLook) {
    this.look = look;
    this.captcha = new Captcha(host, (waiting) => {
      this.prompt.textContent = waiting ? look().prompt : "";
    });
  }

  /** Renders the widget ahead of the call that needs its token; a failure is said when that call asks for one. */
  show(config: CaptchaConfig): void {
    const { theme, locale } = this.look();
    const shown = this.captcha.show(config, theme, locale);
    this.sync();
    shown.catch(() => this.sync());
  }

  take(config: CaptchaConfig): Promise<string> {
    const { theme, locale } = this.look();
    const taken = this.captcha.take(config, theme, locale);
    this.sync();
    return taken.finally(() => this.sync());
  }

  /** Takes the widget away, as for another project or another flow. */
  reset(): void {
    this.captcha.remove();
    this.sync();
  }

  private sync(): void {
    this.element.hidden = !this.captcha.placed;
  }
}
