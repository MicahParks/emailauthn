"use client";

import {
  type Completion,
  type Emailauthn,
  type EmailauthnSignInElement,
  type EmailauthnUserButtonElement,
  type EmailauthnUserProfileElement,
  type FlowBackend,
  type FlowError,
  type Strings,
  defineElements,
} from "@micahparks/emailauthn-web";
import {
  type CSSProperties,
  type ForwardedRef,
  type ReactElement,
  type ReactNode,
  createElement,
  forwardRef,
  useCallback,
  useContext,
  useEffect,
  useRef,
} from "react";

import { ClientContext } from "./provider.js";

defineElements();

interface HostProps {
  /** The client to act for, in place of the provider's. */
  client?: Emailauthn;
  /** In place of a client: the instance's public URL plus `/api`, and a publishable key. */
  baseUrl?: string;
  publishableKey?: string;
  /** A BCP 47 tag; otherwise the page's `lang`, then the browser's language. */
  locale?: string;
  /** `"light"` or `"dark"`; otherwise the system's. */
  colorScheme?: "light" | "dark";
  /** Strings that replace the locale's own, by key. */
  strings?: Partial<Strings>;
  id?: string;
  className?: string;
  style?: CSSProperties;
  /** Elements for the element's slots, each with its `slot` attribute. */
  children?: ReactNode;
}

type Attributes = Record<string, string | boolean | undefined>;
type Handlers = Record<string, ((detail: never) => void) | undefined>;

/** What one element renders beyond what every element shares. */
interface Own {
  attributes: Attributes;
  /** Set on the element as properties, never rendered. */
  properties?: Record<string, unknown>;
  /** Listeners by event type. */
  handlers: Handlers;
  /** A child rendered after the caller's. */
  extra?: ReactNode;
}

/** `"card"` (the default), `"page"` to fill the viewport with the card centered, or `"bare"` for no frame. */
type Layout = "card" | "page" | "bare";

function same(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (typeof a !== "object" || typeof b !== "object" || a === null || b === null) return false;
  const keys = Object.keys(a);
  return (
    keys.length === Object.keys(b).length &&
    keys.every((key) => (a as Record<string, unknown>)[key] === (b as Record<string, unknown>)[key])
  );
}

/**
 * Renders a custom element. React 18 writes every prop of one as an attribute, so the attributes are
 * rendered and the properties (`client`, `strings`, `backend`) and the event listeners are set on the
 * element once it is in the page.
 */
function useHost<Host extends HTMLElement>(
  tag: string,
  props: HostProps,
  forwarded: ForwardedRef<Host>,
  { attributes, properties, handlers, extra }: Own,
): ReactElement {
  const host = useRef<Host | null>(null);
  const applied = useRef<{ to: Host | null; values: Record<string, unknown> }>({ to: null, values: {} });
  const listening = useRef(handlers);
  const provided = useContext(ClientContext);
  const wanted: Record<string, unknown> = {
    client: props.client ?? (props.baseUrl && props.publishableKey ? undefined : (provided ?? undefined)),
    strings: props.strings,
    ...properties,
  };

  useEffect(() => {
    listening.current = handlers;
    const element = host.current;
    if (!element) return;
    if (applied.current.to !== element) applied.current = { to: element, values: {} };
    const { values } = applied.current;
    for (const [name, value] of Object.entries(wanted)) {
      if (!(name in values) && value === undefined) continue;
      if (name in values && same(values[name], value)) continue;
      values[name] = value;
      (element as unknown as Record<string, unknown>)[name] = value ?? null;
    }
  });

  const types = Object.keys(handlers).join(" ");
  useEffect(() => {
    const element = host.current;
    if (!element) return;
    const listeners = types.split(" ").map((type) => {
      const listener = (event: Event) => {
        if (event.target === element) listening.current[type]?.((event as CustomEvent).detail as never);
      };
      element.addEventListener(type, listener);
      return () => element.removeEventListener(type, listener);
    });
    return () => listeners.forEach((remove) => remove());
  }, [types]);

  const ref = useCallback(
    (element: Host | null) => {
      host.current = element;
      if (typeof forwarded === "function") forwarded(element);
      else if (forwarded) forwarded.current = element;
    },
    [forwarded],
  );

  const rendered: Record<string, unknown> = { ref, id: props.id, class: props.className, style: props.style };
  const all: Attributes = {
    "base-url": props.baseUrl,
    "publishable-key": props.publishableKey,
    locale: props.locale,
    "color-scheme": props.colorScheme,
    ...attributes,
  };
  for (const [name, value] of Object.entries(all)) {
    if (value === true) rendered[name] = "";
    else if (typeof value === "string") rendered[name] = value;
  }
  return createElement(tag, rendered, props.children, extra);
}

// The CAPTCHA widget renders into a child of the element: one React owns, so React keeps it.
const captchaSlot = createElement("div", { slot: "captcha" });

export interface SignInProps extends HostProps {
  layout?: Layout;
  /** The level of each step's heading, in place of the layout's: 1 where the form is the page's main content. */
  headingLevel?: 1 | 2 | 3 | 4 | 5 | 6;
  /** What the email carries, in place of the project's own preset. */
  preset?: "code" | "link" | "code-and-link";
  /** Where a magic link lands: a page of yours that renders this component. */
  redirectUri?: string;
  /** In place of the project's own name, logos, and icon. */
  productName?: string;
  logo?: string;
  logoDark?: string;
  icon?: string;
  /** Where the page goes once signed in. */
  afterSignInUrl?: string;
  /** An address to start with. */
  email?: string;
  autoFocus?: boolean;
  /** Leave a `token` or `flow_result` in the URL alone: another element or page lands magic links and social returns. */
  noLinkLanding?: boolean;
  /** Runs the flow in place of the client; keep the same object between renders. */
  backend?: FlowBackend;
  onSignIn?: (completion: Completion) => void;
  onError?: (error: FlowError) => void;
  onStep?: (step: string) => void;
}

/** `<emailauthn-sign-in>`: the sign-in form. */
export const SignIn = forwardRef<EmailauthnSignInElement, SignInProps>(function SignIn(props, ref) {
  return useHost("emailauthn-sign-in", props, ref, {
    attributes: {
      layout: props.layout,
      "heading-level": props.headingLevel === undefined ? undefined : String(props.headingLevel),
      preset: props.preset,
      "redirect-uri": props.redirectUri,
      "product-name": props.productName,
      logo: props.logo,
      "logo-dark": props.logoDark,
      icon: props.icon,
      "after-sign-in-url": props.afterSignInUrl,
      email: props.email,
      autofocus: props.autoFocus,
      "no-link-landing": props.noLinkLanding,
    },
    properties: { backend: props.backend },
    handlers: {
      "emailauthn-sign-in": props.onSignIn,
      "emailauthn-error": props.onError,
      "emailauthn-step": props.onStep && ((detail: { step: string }) => props.onStep?.(detail.step)),
    },
    extra: captchaSlot,
  });
});

export interface UserButtonProps extends HostProps {
  /** Show the address beside the avatar. */
  showEmail?: boolean;
  /** Where the menu opens: `"bottom-end"` (the default), `"bottom-start"`, `"top-end"`, `"top-start"`. */
  placement?: "bottom-end" | "bottom-start" | "top-end" | "top-start";
  /** Where the page goes once signed out. */
  afterSignOutUrl?: string;
  onSignOut?: () => void;
}

/** `<emailauthn-user-button>`: the signed-in user's avatar and menu. Children with `slot="menu"` are its items. */
export const UserButton = forwardRef<EmailauthnUserButtonElement, UserButtonProps>(function UserButton(props, ref) {
  return useHost("emailauthn-user-button", props, ref, {
    attributes: {
      "show-email": props.showEmail,
      placement: props.placement,
      "after-sign-out-url": props.afterSignOutUrl,
    },
    handlers: { "emailauthn-sign-out": props.onSignOut },
  });
});

export interface UserProfileProps extends HostProps {
  layout?: Layout;
  /**
   * Which sections to show, in order: `"email"`, `"password"`, `"passkeys"`, `"two-step"`, `"social"`,
   * `"sessions"`, or `"session"` for this device alone. All but the last when omitted; one the project has
   * no use for is left out.
   */
  sections?: readonly string[];
  /** Where a link in a verification email lands and a social provider returns: a page that renders this component. */
  redirectUri?: string;
  /** Leave a `token` in the URL alone: another element or page lands magic links. */
  noLinkLanding?: boolean;
  /** The user changed something in the section of that id. */
  onChange?: (section: string) => void;
  /** A change was refused. */
  onError?: (error: FlowError) => void;
}

/** `<emailauthn-user-profile>`: the signed-in user's account. */
export const UserProfile = forwardRef<EmailauthnUserProfileElement, UserProfileProps>(function UserProfile(props, ref) {
  return useHost("emailauthn-user-profile", props, ref, {
    attributes: {
      layout: props.layout,
      sections: props.sections?.join(" "),
      "redirect-uri": props.redirectUri,
      "no-link-landing": props.noLinkLanding,
    },
    handlers: {
      "emailauthn-change": props.onChange && ((detail: { section: string }) => props.onChange?.(detail.section)),
      "emailauthn-error": props.onError,
    },
    extra: captchaSlot,
  });
});
