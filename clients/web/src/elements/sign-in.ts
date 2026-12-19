import { pendingLink } from "../core/account.js";
import {
  type ProjectConfig,
  type ProjectConfigOverrides,
  defaultProjectConfig,
  mergeProjectConfig,
} from "../core/config.js";
import type { Completion, FlowBackend, FlowUpdate } from "../core/flow/backend.js";
import { doneStep, landingStep } from "../core/flow/email.js";
import type { Flow, FlowError, FlowOptions, Transition } from "../core/flow/machine.js";
import { doneTransition, emailStart } from "../core/flow/shared.js";
import { format } from "../core/i18n/index.js";
import { noUser } from "../core/token.js";
import { commonAttributes } from "./base.js";
import { h, navigable } from "./dom.js";
import { FlowElement, claimResume } from "./flow-element.js";
import { working } from "./ui.js";

const presets: readonly string[] = ["code", "link", "code-and-link"] satisfies NonNullable<FlowOptions["preset"]>[];

const headings = ["h1", "h2", "h3", "h4", "h5", "h6"] as const;

/**
 * Whether the step stays though the browser is signed in: recovery codes are shown once, and a link may ask
 * about another device. A link that can do nothing any more gives way to the session.
 */
function outlasts(flow: Flow): boolean {
  const { step } = flow.getState();
  return ["recovery-codes", "approval", "decided"].includes(step) || flow.at(landingStep)?.failure === null;
}

/**
 * `<emailauthn-sign-in>`: the sign-in flow as a form. It asks for whatever the project signs in with (an
 * emailed code or link, a password, a passkey, a social provider), then for a second factor or a new
 * password where the flow wants one, and ends with the page signed in.
 */
export class EmailauthnSignInElement extends FlowElement {
  static readonly observedAttributes = [
    ...commonAttributes,
    "layout",
    "heading-level",
    "preset",
    "redirect-uri",
    "product-name",
    "logo",
    "logo-dark",
    "icon",
  ];

  private readonly logoSlot = h("slot", { name: "logo" });
  private readonly brand = h("header", { class: "brand", part: "brand", hidden: true }, this.logoSlot);
  private readonly links = h("nav", { class: "links", part: "links" });
  private readonly footerSlot = h("slot", { name: "footer" }, this.links);
  private readonly footer = h("footer", { part: "footer", hidden: true }, this.footerSlot);
  private custom: FlowBackend | null = null;
  private reported: ProjectConfig = defaultProjectConfig;
  private prepared = 0;
  private current: Flow | null = null;
  private owner: unknown = null;
  private resumed: Transition | null = null;
  private underWay: FlowUpdate | null = null;
  private error: FlowError | null = null;
  private reportedStep = "";
  private starts = 0;

  constructor() {
    super();
    this.root.append(
      h(
        "div",
        { class: "frame", part: "frame" },
        h("div", { class: "card", part: "card" }, this.brand, this.stage.element, this.footer),
      ),
    );
    this.logoSlot.addEventListener("slotchange", () => this.showBrand());
    this.footerSlot.addEventListener("slotchange", () => this.showFooter());
  }

  /** The flow in progress, for reading its state; null until the element is ready. */
  get flow(): Flow | null {
    return this.current;
  }

  /**
   * What the flow calls in place of `emailauthn.v1` with the client's key: the project's config and the
   * flow's RPCs. With one set, the element needs no client and follows no session: finishing is whatever
   * the backend's `Completion` means.
   */
  get backend(): FlowBackend | null {
    return this.custom;
  }

  set backend(backend: FlowBackend | null) {
    if (backend === this.custom) return;
    this.custom = backend;
    if (this.isConnected) this.start();
  }

  protected override get needsClient(): boolean {
    return this.custom === null;
  }

  protected start(): void {
    const owner = this.custom ?? this.resolved;
    if (this.current && owner === this.owner) {
      this.attach(this.current);
      return;
    }
    const start = ++this.starts;
    this.owner = owner;
    this.current?.dispose();
    this.current = null;
    this.stage.reset();
    this.stage.element.replaceChildren(working(this.text.loading));
    // A return from linking a social account is the profile's to finish.
    const linking = !this.custom && this.resolved !== null && pendingLink.has(this.resolved);
    if (!this.hasAttribute("no-link-landing")) this.resumed ??= claimResume(linking ? ["flow_result"] : []);
    void this.prepare(start);
  }

  protected sessionChanged(): void {
    if (this.current) this.reconcile();
    else this.open(this.starts);
  }

  protected restyle(): void {
    this.showBranding();
    if (this.current) this.stage.draw(this.host(this.current));
  }

  protected override attributeChanged(name: string): void {
    if (name === "product-name" || name === "logo" || name === "logo-dark" || name === "icon") {
      this.config = mergeProjectConfig(this.reported, this.attributeConfig());
    }
    if (this.current) this.current.options = this.flowOptions();
    if (name !== "color-scheme" && name !== "redirect-uri") this.restyle();
  }

  protected override teardown(): void {
    super.teardown();
    this.stage.clear();
  }

  protected override flowOptions(): FlowOptions & { returnUri: string } {
    const preset = this.getAttribute("preset") ?? "";
    return {
      ...super.flowOptions(),
      preset: presets.includes(preset) ? (preset as FlowOptions["preset"]) : undefined,
    };
  }

  private async prepare(start: number): Promise<void> {
    const backend = this.custom ?? this.resolved?.flowBackend;
    if (!backend) return;
    const reported = await backend.config().catch((error: unknown) => {
      console.error(`<${this.localName}>: the project's config could not be fetched`, error);
      return defaultProjectConfig;
    });
    if (start !== this.starts) return;
    // What the page's URL resumes comes first: a link or a provider's answer is newer than the flow it left.
    const underWay = this.resumed ? null : ((await backend.resume?.().catch(() => null)) ?? null);
    if (start !== this.starts) return;
    this.underWay = underWay;
    this.reported = reported;
    this.prepared = start;
    this.config = mergeProjectConfig(reported, this.attributeConfig());
    this.showBranding();
    this.captcha.reset();
    this.open(start);
  }

  private open(start: number): void {
    const backend = this.custom ?? this.resolved?.flowBackend;
    if (start !== this.starts || start !== this.prepared || !backend || this.current) return;
    const session = this.custom ? null : this.session;
    if (session?.status === "loading" && !this.resumed) return;
    const update = this.resumed ? null : this.underWay;
    const initial =
      this.resumed ??
      (session?.status === "signed-in"
        ? doneTransition({ user: session.user ?? noUser, userCreated: false })
        : update
          ? undefined
          : emailStart(this.getAttribute("email") ?? ""));
    this.resumed = null;
    this.underWay = null;
    const flow = this.browserFlow({
      backend,
      leave: (url) => {
        if (!navigable(url)) return;
        // The answer this page leaves for is its own, whatever link the profile once left for.
        if (this.resolved) pendingLink.take(this.resolved);
        location.assign(url);
      },
      initial,
      ...(update && !initial && { update }),
    });
    this.current = flow;
    this.stage.reset();
    this.attach(flow);
  }

  private attach(flow: Flow): void {
    this.until(
      flow.subscribe(() => {
        if (flow === this.current) this.flowChanged(flow);
      }),
    );
    this.flowChanged(flow);
  }

  private flowChanged(flow: Flow): void {
    const state = flow.getState();
    const { arrived, first } = this.stage.show(this.host(flow), this.hasAttribute("autofocus"));
    if (arrived) {
      // An email that goes out with the address needs its CAPTCHA token ready; any other step asks when it sends.
      const { captcha, firstFactors } = this.config;
      if (state.step === "email" && captcha && !firstFactors.includes("password")) this.captcha.show(captcha);
      this.emit("emailauthn-step", { step: state.step });
      const done = flow.at(doneStep);
      if (done) this.finish(done.completion, !first);
    }
    if (state.error && state.error !== this.error) this.reportError(state.error);
    if (state.step === "stopped" && !state.busy && state.step !== this.reportedStep) {
      console.error(
        `<${this.localName}>: the project asks for a sign-in step this version does not render.`,
        state.data,
      );
    }
    this.reportedStep = state.step;
    this.error = state.error;
    if (!state.busy) this.reconcile();
  }

  private finish(completion: Completion, arrived: boolean): void {
    if (arrived) this.emit("emailauthn-sign-in", completion);
    this.follow("after-sign-in-url");
  }

  /** Brings the flow in line with the session: signed in elsewhere finishes it, signed out reopens it. */
  private reconcile(): void {
    const flow = this.current;
    const session = this.custom ? null : this.session;
    if (!flow || !session || flow.getState().busy) return;
    const { step } = flow.getState();
    if (outlasts(flow)) return;
    if (session.status === "signed-in" && step !== "done") {
      flow.go(doneTransition({ user: session.user ?? noUser, userCreated: false }));
    } else if (session.status === "signed-out" && step === "done") {
      flow.go(emailStart());
    }
  }

  private host(flow: Flow) {
    const product = this.config.branding.productName;
    return this.viewHost(flow, {
      title: product ? format(this.text.titleProduct, { product }) : this.text.title,
      linkOnly: (this.flowOptions().preset ?? this.config.emailPreset) === "link",
      restartable: true,
      heading: (title) => h(this.headingTag(), { class: "title", part: "title", tabindex: "-1" }, title),
    });
  }

  /** The level `heading-level` names, else the page's first in the `page` layout and a second elsewhere. */
  private headingTag(): (typeof headings)[number] {
    const level = headings[Number(this.getAttribute("heading-level")) - 1];
    return level ?? (this.getAttribute("layout") === "page" ? "h1" : "h2");
  }

  private attributeConfig(): ProjectConfigOverrides {
    return {
      branding: {
        productName: this.getAttribute("product-name") ?? undefined,
        logoUrl: this.getAttribute("logo") ?? undefined,
        logoDarkUrl: this.getAttribute("logo-dark") ?? undefined,
        iconUrl: this.getAttribute("icon") ?? undefined,
      },
    };
  }

  private showBranding(): void {
    const { productName, logoUrl, logoDarkUrl, iconUrl } = this.config.branding;
    this.showBrandColors();
    const twoSchemes = logoDarkUrl !== "" && logoDarkUrl !== logoUrl;
    const image = (src: string, name: string, part: string) => {
      const img = h("img", { class: name, part, src, alt: productName, referrerpolicy: "no-referrer" });
      img.addEventListener("error", () => {
        img.remove();
        this.showBrand();
      });
      return img;
    };
    this.logoSlot.replaceChildren(
      ...(logoUrl === "" ? [] : [image(logoUrl, twoSchemes ? "logo light" : "logo", "logo")]),
      ...(logoUrl !== "" && twoSchemes ? [image(logoDarkUrl, "logo dark", "logo")] : []),
      ...(iconUrl === "" ? [] : [image(iconUrl, "brand-icon", "brand-icon")]),
    );
    this.showBrand();
    const text = this.text;
    const { termsUrl, privacyUrl, supportUrl } = this.config.links;
    const link = (url: string, label: string) =>
      url && navigable(url)
        ? [h("a", { href: url, target: "_blank", rel: "noopener noreferrer", part: "link" }, label)]
        : [];
    this.links.replaceChildren(
      ...link(termsUrl, text.terms),
      ...link(privacyUrl, text.privacy),
      ...link(supportUrl, text.support),
    );
    this.showFooter();
  }

  private showFooter(): void {
    this.footer.hidden = this.footerSlot.assignedNodes().length === 0 && this.links.childElementCount === 0;
  }

  /** With a logo and an icon, the brand header swaps them by the frame's width; with one, it shows that one. */
  private showBrand(): void {
    const own = [...this.logoSlot.children];
    const icon = own.some((image) => image.classList.contains("brand-icon"));
    this.brand.classList.toggle("swap", icon && own.length > 1);
    this.brand.hidden = this.logoSlot.assignedNodes().length === 0 && own.length === 0;
  }
}
