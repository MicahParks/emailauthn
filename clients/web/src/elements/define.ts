import type { Completion } from "../core/flow/backend.js";
import type { FlowError } from "../core/flow/machine.js";
import { EmailauthnSignInElement } from "./sign-in.js";
import { EmailauthnUserButtonElement } from "./user-button.js";
import { EmailauthnUserProfileElement } from "./user-profile.js";

const elements = {
  "emailauthn-sign-in": EmailauthnSignInElement,
  "emailauthn-user-button": EmailauthnUserButtonElement,
  "emailauthn-user-profile": EmailauthnUserProfileElement,
};

/** Registers the elements, where there is a registry and each name is still free. */
export function defineElements(): void {
  if (typeof customElements === "undefined") return;
  for (const [name, element] of Object.entries(elements)) {
    if (!customElements.get(name)) customElements.define(name, element);
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "emailauthn-sign-in": EmailauthnSignInElement;
    "emailauthn-user-button": EmailauthnUserButtonElement;
    "emailauthn-user-profile": EmailauthnUserProfileElement;
  }

  interface HTMLElementEventMap {
    /** A sign-in finished in this tab, or another tab of the origin signed in. */
    "emailauthn-sign-in": CustomEvent<Completion>;
    "emailauthn-sign-out": CustomEvent<null>;
    /** The flow showed a failure, or a change to the account was refused. */
    "emailauthn-error": CustomEvent<FlowError>;
    /** The flow arrived at a step. */
    "emailauthn-step": CustomEvent<{ step: string }>;
    /** The user changed its account in the profile's section of that id. */
    "emailauthn-change": CustomEvent<{ section: string }>;
  }
}

defineElements();
