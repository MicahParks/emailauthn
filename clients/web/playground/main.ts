import {
  EmailauthnError,
  type FlowBackend,
  type FlowUpdate,
  type WireFlow,
  backendExchange,
  configure,
  createEmailauthn,
  defaultProjectConfig,
  flowView,
} from "../src/index.js";

// Every knob is a query parameter, so a test or a person reaches any state by URL:
//   base, key        the instance and its publishable key (default: this origin's /api, which the tests mock)
//   show             which elements to place: sign-in, user-button, user-profile (default: all)
//   client           "attributes" sets base-url and publishable-key on each element instead of configure()
//   storage          "memory", or "exchange" for the backend exchange at /session
//   backend          "custom" gives the sign-in element a backend of the page's own; "resumed", one whose
//                    flow already waits for its code
//   menu, footer     "1" fills those slots
//   captcha          "own" gives the sign-in element a captcha slot element of the page's
//   passkeys         "none" is a browser without WebAuthn; "button" one whose autofill offers no passkeys
//   sections         the profile's sections, by id
//   an attribute     of the sign-in element, by its name (layout, preset, locale, color-scheme, …)
const query = new URLSearchParams(location.search);

const baseUrl = query.get("base") ?? `${location.origin}/api`;
const publishableKey = query.get("key") ?? "ea_pk_playground";
const show = (query.get("show") ?? "sign-in,user-button,user-profile").split(",");
const byAttributes = query.get("client") === "attributes";
const storage = query.get("storage");

const signInAttributes = [
  "layout",
  "preset",
  "locale",
  "color-scheme",
  "redirect-uri",
  "product-name",
  "logo",
  "logo-dark",
  "icon",
  "after-sign-in-url",
  "email",
  "autofocus",
  "no-link-landing",
];

if (query.get("passkeys") === "none") Reflect.deleteProperty(globalThis, "PublicKeyCredential");
if (query.get("passkeys") === "button" && globalThis.PublicKeyCredential) {
  PublicKeyCredential.isConditionalMediationAvailable = async () => false;
}

const scheme = query.get("color-scheme");
if (scheme === "light" || scheme === "dark") document.documentElement.dataset["scheme"] = scheme;

const options = {
  baseUrl,
  publishableKey,
  ...(storage === "memory" && { storage: "memory" as const }),
  ...(storage === "exchange" && { exchange: backendExchange("/session") }),
};
const client = byAttributes ? createEmailauthn(options) : configure(options);
Object.assign(globalThis, { playground: client });

const events = document.querySelector("#events")!;
for (const type of [
  "emailauthn-sign-in",
  "emailauthn-sign-out",
  "emailauthn-error",
  "emailauthn-step",
  "emailauthn-change",
] as const) {
  document.addEventListener(type, (event) => {
    events.append(`${type} ${JSON.stringify((event as CustomEvent).detail)}\n`);
  });
}

function place<Tag extends keyof HTMLElementTagNameMap>(tag: Tag, parent: Element): HTMLElementTagNameMap[Tag] {
  const element = document.createElement(tag);
  if (byAttributes) {
    element.setAttribute("base-url", baseUrl);
    element.setAttribute("publishable-key", publishableKey);
  }
  for (const name of ["color-scheme", "locale"]) {
    const value = query.get(name);
    if (value !== null) element.setAttribute(name, value);
  }
  parent.append(element);
  return element;
}

const main = document.querySelector("main")!;

if (show.includes("user-button")) {
  const header = document.querySelector("header")!;
  header.append(Object.assign(document.createElement("strong"), { textContent: "Acme" }));
  const userButton = place("emailauthn-user-button", header);
  userButton.setAttribute("show-email", "");
  const afterSignOutUrl = query.get("after-sign-out-url");
  if (afterSignOutUrl !== null) userButton.setAttribute("after-sign-out-url", afterSignOutUrl);
  userButton.append(Object.assign(document.createElement("span"), { slot: "signed-out", textContent: "Signed out" }));
  if (query.get("menu") === "1") {
    userButton.append(
      Object.assign(document.createElement("a"), { slot: "menu", href: "#account", textContent: "Account" }),
      Object.assign(document.createElement("button"), { slot: "menu", type: "button", textContent: "Billing" }),
    );
  }
}

if (show.includes("sign-in")) {
  const signIn = document.createElement("emailauthn-sign-in");
  if (byAttributes) {
    signIn.setAttribute("base-url", baseUrl);
    signIn.setAttribute("publishable-key", publishableKey);
  }
  for (const name of signInAttributes) {
    const value = query.get(name);
    if (value !== null) signIn.setAttribute(name, value);
  }
  if (query.get("footer") === "1") {
    const terms = Object.assign(document.createElement("span"), { slot: "footer" });
    terms.append(
      "By continuing you agree to the ",
      Object.assign(document.createElement("a"), { href: "#terms", textContent: "terms" }),
      ".",
    );
    signIn.append(terms);
  }
  if (query.get("captcha") === "own") {
    signIn.append(Object.assign(document.createElement("div"), { slot: "captcha", id: "own" }));
  }
  const backend = query.get("backend");
  if (backend === "custom" || backend === "resumed") signIn.backend = pageBackend(backend === "resumed");
  main.append(signIn);
}

if (show.includes("user-profile")) {
  const profile = place("emailauthn-user-profile", main);
  const sections = query.get("sections");
  if (sections !== null) profile.setAttribute("sections", sections.replaceAll(",", " "));
  profile.toggleAttribute("no-link-landing", query.has("no-link-landing"));
}

/** A backend of the page's own, as the hosted sign-in page has: no key, no session, one flow whose code is 246810. */
function pageBackend(resumed: boolean): FlowBackend {
  const waiting: WireFlow = {
    email: "grace@example.com",
    step: "FLOW_STEP_FIRST_FACTOR",
    emailChallenge: { preset: "EMAIL_PRESET_CODE_ONLY", codeLength: 6 },
  };
  const flow: WireFlow = {
    name: "flows/page",
    intent: "FLOW_INTENT_SIGN_IN",
    state: "FLOW_STATE_ACTIVE",
    step: "FLOW_STEP_IDENTIFY",
    ...(resumed && waiting),
  };
  const update = (done = false): FlowUpdate => ({
    flow: flowView(flow),
    completion: done
      ? {
          user: { name: "users/page", id: "page", email: flow.email ?? "", emailVerified: true, claims: {} },
          userCreated: false,
        }
      : null,
    extras: {},
  });
  return {
    config: async () => ({
      ...defaultProjectConfig,
      branding: { ...defaultProjectConfig.branding, productName: "Hosted" },
    }),
    create: async (request) => {
      Object.assign(flow, {
        email: request.email,
        state: "FLOW_STATE_ACTIVE",
        step: "FLOW_STEP_FIRST_FACTOR",
        emailChallenge: { preset: "EMAIL_PRESET_CODE_ONLY", codeLength: 6 },
      });
      return update();
    },
    advance: async (_name, input) => {
      if (input.emailCode === undefined) return update();
      if (input.emailCode !== "246810") {
        throw new EmailauthnError({ code: "invalid_argument", reason: "CODE_INCORRECT", message: "wrong code" });
      }
      Object.assign(flow, { state: "FLOW_STATE_COMPLETED", step: "FLOW_STEP_DONE" });
      return update(true);
    },
    get: async () => update(),
    confirm: async () => update(),
    verifyLink: async () => ({ kind: "flow", update: update(true) }),
    ...(resumed && { resume: async () => update() }),
  };
}
