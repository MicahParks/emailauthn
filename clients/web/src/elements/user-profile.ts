import { type Account, type StepUp, createAccount, pendingLink, stepUpFor } from "../core/account.js";
import type { Emailauthn } from "../core/client.js";
import { EmailauthnError } from "../core/errors.js";
import type { FlowUpdate } from "../core/flow/backend.js";
import { approvalStep, doneStep, landingStep } from "../core/flow/email.js";
import type { SignInFlowInit } from "../core/flow/index.js";
import { type Flow, type FlowError, type Transition, flowError } from "../core/flow/machine.js";
import { type DoneData, abandon, emailInput } from "../core/flow/shared.js";
import { noPlaceToContinue } from "../core/flow/social.js";
import type { CreateFlowRequest, User } from "../core/wire.js";
import { commonAttributes } from "./base.js";
import { h, navigable } from "./dom.js";
import { FlowElement, claimResume } from "./flow-element.js";
import type { ProfileContext, ProfileSection } from "./profile/context.js";
import { defaultSections, sections } from "./profile/index.js";
import { Modal } from "./profile/modal.js";
import { type Region, button, failureText, paragraph, region, working } from "./ui.js";

/** A section's place on the page: its heading, where it says what happened, and what it shows. */
interface Block {
  readonly element: HTMLElement;
  readonly heading: HTMLHeadingElement;
  readonly status: Region;
  readonly error: Region;
  readonly body: HTMLElement;
  /** True when the account changed while a form stood open here: it is drawn again once the form closes. */
  stale: boolean;
}

/** The sections that show what the session alone knows. */
const readable = (id: string): boolean => id === "email" || id === "session";

/** A flow in the dialog that ended without what it was for. */
class FlowEnded extends Error {
  constructor(readonly failure: FlowError) {
    super(failure.detail);
  }
}

/** Takes a social provider's answer to a link out of the address bar, with the flow the page left on. */
function claimLink(client: Emailauthn): { flow: string; result: string } | null {
  const flow = pendingLink.take(client);
  const url = new URL(location.href);
  const result = url.searchParams.get("flow_result");
  if (!flow || !result) return null;
  url.searchParams.delete("flow_result");
  history.replaceState(history.state, "", url.href);
  return { flow, result };
}

/**
 * `<emailauthn-user-profile>`: the signed-in user's account as a list of sections, each managing one thing
 * the user signs in with: its addresses, password, passkeys, authenticator app, connected accounts, and
 * devices. `sections` names which and in what order; its `signed-out` slot shows while no one is signed in.
 * A change the project guards with a recent sign-in asks the user to prove who it is, in a dialog, first.
 * A link from a verification email lands here too, in the same dialog.
 */
export class EmailauthnUserProfileElement extends FlowElement {
  static readonly observedAttributes = [...commonAttributes, "layout", "sections", "redirect-uri"];

  private readonly frame = h("div", { class: "frame", part: "frame" });
  private readonly card = h("div", { class: "card sections", part: "card" });
  private readonly modal = new Modal();
  private readonly blocks = new Map<string, Block>();
  private lists = new Map<string, unknown>();
  /** The sections whose own change the next drawing shows. */
  private readonly changed = new Set<string>();
  private account: Account | null = null;
  private user: User | null = null;
  private limited = false;
  private loadedFor = "";
  private loads = 0;
  private linked: { flow: string; result: string } | null = null;

  constructor() {
    super();
    this.root.append(this.frame, this.modal.element);
  }

  protected start(): void {
    this.loadedFor = "";
    this.account = this.resolved ? createAccount(this.resolved) : null;
    if (this.resolved) this.linked ??= claimLink(this.resolved);
    this.sync();
  }

  protected sessionChanged(): void {
    this.sync();
  }

  protected restyle(): void {
    this.blocks.clear();
    if (this.user) this.draw();
  }

  protected override attributeChanged(name: string): void {
    if (name === "locale") this.restyle();
    else if ((name === "sections" || name === "layout") && this.user) this.draw();
  }

  protected override teardown(): void {
    super.teardown();
    this.modal.dismiss();
  }

  /** Brings the page in line with the session: the account of whoever is signed in, or the `signed-out` slot. */
  private sync(): void {
    const state = this.session;
    if (!this.account || state?.status !== "signed-in" || !state.user) {
      this.loads++;
      this.loadedFor = "";
      this.user = null;
      this.modal.dismiss();
      this.frame.replaceChildren(...(state?.status === "signed-out" ? [h("slot", { name: "signed-out" })] : []));
      return;
    }
    if (state.user.name === this.loadedFor) return;
    this.loadedFor = state.user.name;
    this.user = null;
    this.blocks.clear();
    void this.load();
  }

  private async load(): Promise<void> {
    const client = this.resolved;
    if (!client) return;
    const text = this.text;
    const retry = button("outline", text.tryAgain, () => void this.load());
    this.card.setAttribute("lang", this.spokenLocale);
    this.card.replaceChildren(this.headline(), working(text.loading));
    this.frame.replaceChildren(this.card);
    const name = this.loadedFor;
    try {
      this.config = await client.config();
      this.showBrandColors();
      await this.refresh();
    } catch (error) {
      if (name !== this.loadedFor) return;
      const failure = flowError(error);
      console.error(`<${this.localName}>: the account could not be read`, error);
      this.card.replaceChildren(
        this.headline(),
        h("p", { class: "message danger", part: "error", role: "alert" }, this.explain(failure)),
        retry.element,
      );
      return;
    }
    const linked = this.linked;
    this.linked = null;
    if (linked) {
      await this.change(
        "social",
        () => client.userFlowBackend.advance(linked.flow, { socialResult: linked.result }),
        text.changesSaved,
      );
    }
    const landing = this.limited || this.hasAttribute("no-link-landing") ? null : claimResume(["flow_result"]);
    if (landing) await this.land(client, landing);
  }

  /** Reads the user and what every section lists again, then draws; the newest read wins. */
  private async refresh(): Promise<void> {
    const account = this.account;
    if (!account) return;
    const load = ++this.loads;
    // With no access token on the page there is no call to make for the user: the session says what it can.
    this.limited = this.session?.accessToken === null;
    const user = this.limited ? {} : await account.user();
    const shown = this.wanted({ config: this.config, user });
    const loaded = await Promise.all(
      shown.map(async (section): Promise<[string, unknown]> => {
        const list = await section.load?.({ account }).catch((error: unknown) => {
          console.error(`<${this.localName}>: ${section.id} could not be read`, error);
          return undefined;
        });
        return [section.id, list];
      }),
    );
    if (load !== this.loads) return;
    this.user = user;
    this.lists = new Map(loaded);
    this.draw();
  }

  /**
   * The sections to show, in the order the `sections` attribute names them. A page with no access token
   * shows the address and this device alone.
   */
  private wanted(context: Pick<ProfileContext, "config" | "user">): ProfileSection[] {
    const named = this.getAttribute("sections")?.split(/\s+/) ?? defaultSections;
    const ids = this.limited ? named.map((id) => (id === "sessions" ? "session" : id)).filter(readable) : named;
    return [...new Set(ids)].flatMap((id) => {
      const section = sections[id];
      return section && (section.shown?.(context) ?? true) ? [section] : [];
    });
  }

  private headline(): HTMLElement {
    return h(
      this.getAttribute("layout") === "page" ? "h1" : "h2",
      { class: "title", part: "title" },
      this.text.profileTitle,
    );
  }

  /** Draws the sections. One with an open form waits until the form closes, unless the change was its own. */
  private draw(): void {
    const user = this.user;
    if (!user) return;
    const text = this.text;
    const shown = this.wanted({ config: this.config, user }).flatMap((section) => {
      const context = this.context(section.id);
      if (!context) return [];
      const block = this.blocks.get(section.id) ?? this.newBlock(section);
      this.blocks.set(section.id, block);
      block.stale = !this.changed.has(section.id) && block.body.querySelector("form") !== null;
      if (block.stale) return [block.element];
      const list = this.lists.get(section.id);
      block.body.replaceChildren(
        ...(section.load && list === undefined
          ? [paragraph(text.errorNetwork, "quiet")]
          : section.render(context, list).filter((child) => child !== null && child !== false && child !== undefined)),
      );
      return [block.element];
    });
    this.changed.clear();
    this.card.setAttribute("lang", this.spokenLocale);
    // A section put in the page again would lose the focus of whoever is typing in it.
    const placed = this.card.querySelectorAll(":scope > section");
    if (placed.length > 0 && placed.length === shown.length && shown.every((element, at) => element === placed[at])) {
      this.card.firstElementChild?.replaceWith(this.headline());
    } else this.card.replaceChildren(this.headline(), ...shown);
  }

  private newBlock(section: ProfileSection): Block {
    const heading = h(
      "h3",
      { id: `section-${section.id}`, part: "section-title", tabindex: "-1" },
      section.title(this.text, this.config),
    );
    const status = region("status");
    const error = region("alert");
    const body = h("div", { class: "step" });
    const element = h(
      "section",
      { part: `section section-${section.id}`, "aria-labelledby": heading.id },
      heading,
      error.element,
      status.element,
      body,
    );
    const block: Block = { element, heading, status, error, body, stale: false };
    body.addEventListener("click", () => {
      if (!block.stale || body.querySelector("form")) return;
      this.draw();
      if (this.root.activeElement === null) heading.focus();
    });
    return block;
  }

  private context(id: string): ProfileContext | null {
    const { account, user } = this;
    const client = this.resolved;
    const me = this.session?.user;
    if (!account || !user || !client || !me) return null;
    return {
      text: this.text,
      locale: this.spokenLocale,
      config: this.config,
      me,
      user,
      account,
      session: client.session,
      passkeys: this.config.passkeys.enabled ? this.passkeys : null,
      limited: this.limited,
      run: async (work) => (await this.attempt(id, work))?.value,
      change: (work, done) => this.change(id, work, done),
      proveEmail: (intent, address) =>
        this.runFlow({
          intent,
          email: address,
          locale: this.spokenLocale,
          sendEmail: emailInput(this.flowOptions()),
        }),
      showCodes: (codes) => this.modal.showCodes(this.text, codes),
      link: async (provider) => {
        await this.attempt(id, () => this.link(client, provider));
      },
    };
  }

  /**
   * Makes a call for the user. One refused for want of a recent sign-in is made again once the user proved
   * who it is; any other failure shows in the section and answers null.
   */
  private async attempt<Result>(id: string, work: () => Promise<Result>): Promise<{ value: Result } | null> {
    const block = this.blocks.get(id);
    block?.error.set("");
    block?.status.set("");
    try {
      try {
        return { value: await work() };
      } catch (error) {
        const stepUp = stepUpFor(error);
        if (!stepUp) throw error;
        if (!(await this.reauthenticate(stepUp))) return null;
        return { value: await work() };
      }
    } catch (error) {
      const failure = error instanceof FlowEnded ? error.failure : flowError(error);
      block?.error.set(this.explain(failure));
      this.reportError(failure);
      return null;
    }
  }

  private async change(id: string, work: () => Promise<unknown>, done = ""): Promise<void> {
    const outcome = await this.attempt(id, work);
    if (!outcome || outcome.value === false) return;
    const within = this.root.activeElement !== null;
    this.changed.add(id);
    await this.refresh().catch(() => undefined);
    const block = this.blocks.get(id);
    block?.status.set(done);
    // The control that made the change is gone with the old list: its section's heading takes the focus.
    if (within && this.root.activeElement === null) block?.heading.focus();
    this.emit("emailauthn-change", { section: id });
  }

  /** A failure in the user's words; one with no words of its own says only that the change was not made. */
  private explain(failure: FlowError): string {
    const text = this.text;
    return failure.message === "errorUnavailable" ? text.errorAction : failureText(text, this.config, failure);
  }

  private reauthenticate(stepUp: StepUp): Promise<boolean> {
    return this.runFlow({ intent: "FLOW_INTENT_REAUTHENTICATE", locale: this.spokenLocale, minAal: stepUp.aal });
  }

  /** Creates a flow of the user's own; one that emails at once takes the project's CAPTCHA first. */
  private async create(request: CreateFlowRequest): Promise<FlowUpdate | null> {
    const backend = this.resolved?.userFlowBackend;
    if (!backend) return null;
    const { captcha } = this.config;
    const token = () => this.captcha.take(captcha!);
    try {
      return await backend.create({ ...request, ...(captcha && request.email && { captchaToken: await token() }) });
    } catch (error) {
      if (!captcha || EmailauthnError.from(error).reason !== "CAPTCHA_REQUIRED") throw error;
      return backend.create({ ...request, captchaToken: await token() });
    }
  }

  /** Runs a flow the user starts for itself in the dialog: true once it finished, false when the user closed the dialog. */
  private async runFlow(request: CreateFlowRequest): Promise<boolean> {
    const done = await this.converse(async () => {
      const update = await this.create(request);
      return update && { update };
    });
    return done !== null;
  }

  /**
   * Finishes in the dialog what an emailed link opened here is for: an address of the user's, proven, or a
   * sign-in another device asked for.
   */
  private land(client: Emailauthn, landing: Transition): Promise<void> {
    return this.change(
      "email",
      async () => {
        const intent = (await this.converse(async () => ({ initial: landing })))?.intent;
        if (intent === "change-email") await client.session.refresh().catch(() => undefined);
        return intent === "change-email" || intent === "verify-email";
      },
      this.text.changesSaved,
    );
  }

  /**
   * Runs a flow in the dialog with the sign-in form's own steps: how it finished, or null when the user
   * closed the dialog or the flow ended with nothing to say.
   */
  private async converse(
    begin: () => Promise<Pick<SignInFlowInit, "initial" | "update"> | null>,
  ): Promise<DoneData | null> {
    const backend = this.resolved?.userFlowBackend;
    if (!backend) return null;
    const text = this.text;
    let name = "";
    let flow: Flow | null = null;
    let settle: (done: DoneData | null) => void = () => undefined;
    const settled = new Promise<DoneData | null>((resolve) => {
      settle = resolve;
    });
    const close = (done: DoneData | null) => {
      if (!done) abandon(backend, name);
      settle(done);
    };
    const cancel = button("link", text.cancel, () => close(null));
    this.modal.begin(() => close(null), true);
    this.modal.show(working(text.loading), this.captcha.element);
    try {
      const beginning = begin();
      const begun = await Promise.race([beginning, settled.then(() => null)]);
      if (!begun) {
        // Closed before the flow answered: the flow is ended when it does.
        void beginning.then((late) => late?.update && abandon(backend, late.update.flow.name)).catch(() => undefined);
        return null;
      }
      name = begun.update?.flow.name ?? "";
      const running = this.browserFlow({ backend, ...begun });
      flow = running;
      const ended: { failure: FlowError | null } = { failure: null };
      const show = () => {
        const state = running.getState();
        const done = running.at(doneStep);
        if (done) close(done);
        else if (state.step === "email") {
          // Back at the address, the flow is over: one a user starts for itself has no other address to take.
          ended.failure = state.error;
          name = "";
          close(null);
        } else {
          const over =
            state.step === "decided" ||
            running.at(landingStep)?.failure ||
            running.at(approvalStep)?.approval.approvable === false;
          cancel.label(over ? text.continue : text.cancel);
          this.stage.show(this.host(running), true);
          if (this.root.activeElement === this.modal.element) this.stage.focus();
        }
      };
      this.modal.show(this.stage.element, cancel.element);
      const unsubscribe = running.subscribe(show);
      show();
      const done = await settled;
      unsubscribe();
      if (ended.failure) throw new FlowEnded(ended.failure);
      return done;
    } finally {
      flow?.dispose();
      this.stage.reset();
      this.captcha.reset();
      this.modal.close();
    }
  }

  /** Leaves the page for a social provider on a flow that links what it answers to the user. */
  private async link(client: Emailauthn, provider: string): Promise<void> {
    const created = await this.create({ intent: "FLOW_INTENT_LINK_IDENTITY", locale: this.spokenLocale });
    if (!created) return;
    const { returnUri } = this.flowOptions();
    const update = await client.userFlowBackend.advance(created.flow.name, { startSocial: { provider, returnUri } });
    const uri = update.extras.authorizationUri;
    if (!uri || !navigable(uri)) throw noPlaceToContinue();
    pendingLink.note(client, created.flow.name);
    location.assign(uri);
    // The page is on its way out: the button stays busy until it is, or until the user comes back to it.
    await new Promise((resolve) => setTimeout(resolve, 5000));
  }

  private host(flow: Flow) {
    return this.viewHost(flow, {
      title: this.text.reauthTitle,
      linkOnly: this.config.emailPreset === "link",
      restartable: false,
      heading: (title) => this.modal.heading(title),
    });
  }
}
