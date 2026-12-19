import { type ProjectConfig, defaultProjectConfig } from "../core/config.js";
import { type SignInFlowInit, createSignInFlow, resumeFromUrl } from "../core/flow/index.js";
import type { Flow, FlowError, FlowOptions, Transition } from "../core/flow/machine.js";
import { browserPasskeys } from "../core/passkeys.js";
import { EmailauthnElement } from "./base.js";
import { CaptchaBox } from "./captcha.js";
import { Stage } from "./stage.js";
import type { ViewHost } from "./steps/view.js";
import { brandSheet } from "./styles.js";
import { failureText } from "./ui.js";

/** Takes the flow a URL resumes out of the address bar, so a reload or a second element cannot spend it again. */
export function claimResume(except: readonly string[]): Transition | null {
  const resumed = resumeFromUrl(location.href, except);
  if (!resumed) return null;
  history.replaceState(history.state, "", resumed.url);
  return resumed.transition;
}

/** What the elements that run a flow share: the sign-in form, and the profile for its dialog. */
export abstract class FlowElement extends EmailauthnElement {
  protected readonly stage = new Stage();
  protected readonly passkeys = browserPasskeys();
  protected readonly captcha = new CaptchaBox(this, () => ({
    prompt: this.text.captchaPrompt,
    theme: this.scheme(),
    locale: this.spokenLocale,
  }));
  protected config: ProjectConfig = defaultProjectConfig;

  protected browserFlow(init: Pick<SignInFlowInit, "backend" | "leave" | "initial" | "update">): Flow {
    return createSignInFlow({
      ...init,
      config: this.config,
      options: this.flowOptions(),
      captcha: () => this.captcha.take(this.config.captcha!),
      passkeys: this.passkeys,
      paused: () => document.hidden || !this.isConnected,
    });
  }

  protected viewHost(flow: Flow, own: Pick<ViewHost, "title" | "linkOnly" | "restartable" | "heading">): ViewHost {
    const text = this.text;
    return {
      flow,
      text,
      locale: this.spokenLocale,
      config: this.config,
      passkeys: this.passkeys,
      failure: (error) => failureText(text, this.config, error),
      captcha: this.captcha.element,
      ...own,
    };
  }

  /** Where links and providers send the user back: the `redirect-uri` attribute, else this page. */
  protected flowOptions(): FlowOptions & { returnUri: string } {
    const redirectUri = this.getAttribute("redirect-uri") ?? undefined;
    return {
      locale: this.spokenLocale,
      redirectUri,
      returnUri: redirectUri ?? location.origin + location.pathname,
    };
  }

  protected showBrandColors(): void {
    const { brandColor, brandTextColor } = this.config.branding;
    brandSheet(this.root, brandColor, brandTextColor);
  }

  /** Tells the page of a failure; one the strings have no words for goes to the console with the server's. */
  protected reportError(failure: FlowError): void {
    this.emit("emailauthn-error", failure);
    if (failure.message === "errorUnavailable") {
      console.error(`<${this.localName}>: ${failure.reason || failure.code}: ${failure.detail}`);
    }
  }
}
