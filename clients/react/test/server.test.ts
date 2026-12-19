import { type ReactNode, createElement as h } from "react";
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import {
  EmailauthnProvider,
  SignIn,
  SignedIn,
  SignedOut,
  UserButton,
  UserProfile,
  createEmailauthn,
  useEmailauthn,
  useSession,
  useUser,
} from "../src/index.js";

const options = { baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_test" };

function Probe(): ReactNode {
  const session = useSession();
  const user = useUser();
  return h("output", null, `${session.status} ${session.accessToken} ${user?.email ?? "no user"}`);
}

function render(...children: ReactNode[]): string {
  return renderToString(h(EmailauthnProvider, options, ...children));
}

// A server render: Node, with no window, no document, and no custom element registry.
describe("on the server", () => {
  beforeEach(() => {
    vi.stubGlobal("fetch", () => {
      throw new Error("a server render made a request");
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("there is no browser", () => {
    expect([typeof window, typeof document, typeof customElements]).toEqual(["undefined", "undefined", "undefined"]);
  });

  test("the session is loading, so neither SignedIn nor SignedOut renders", () => {
    expect(render(h(SignedIn, null, "in"), h(SignedOut, null, "out"), h(Probe))).toBe(
      "<output>loading null no user</output>",
    );
  });

  test("SignIn renders its element with attributes, its slots, and a place for the CAPTCHA", () => {
    const html = render(
      h(
        SignIn,
        {
          layout: "page",
          preset: "code-and-link",
          redirectUri: "https://app.example.com/sign-in",
          productName: "Acme",
          logo: "/logo.svg",
          logoDark: "/logo-dark.svg",
          icon: "/icon.png",
          afterSignInUrl: "/app",
          email: "ada@example.com",
          locale: "de",
          colorScheme: "dark",
          autoFocus: true,
          noLinkLanding: false,
          id: "sign-in",
          className: "wide",
          style: { maxWidth: 400 },
          strings: { title: "Welcome" },
          onSignIn: () => undefined,
        },
        h("span", { slot: "footer" }, "Terms apply."),
      ),
    );
    expect(html).toBe(
      '<emailauthn-sign-in id="sign-in" class="wide" style="max-width:400px" locale="de" color-scheme="dark"' +
        ' layout="page" preset="code-and-link" redirect-uri="https://app.example.com/sign-in" product-name="Acme"' +
        ' logo="/logo.svg" logo-dark="/logo-dark.svg" icon="/icon.png" after-sign-in-url="/app"' +
        ' email="ada@example.com" autofocus="">' +
        '<span slot="footer">Terms apply.</span><div slot="captcha"></div></emailauthn-sign-in>',
    );
  });

  test("UserButton and UserProfile render their elements", () => {
    const html = render(
      h(
        UserButton,
        { showEmail: true, placement: "top-start", afterSignOutUrl: "/" },
        h("a", { slot: "menu", href: "/account" }, "Account"),
      ),
      h(UserProfile, {
        sections: ["email", "two-step", "sessions"],
        layout: "bare",
        redirectUri: "https://app.example.com/account",
        noLinkLanding: true,
        onChange: () => undefined,
      }),
      h(UserProfile, { ...options, publishableKey: "ea_pk_other" }),
    );
    expect(html).toBe(
      '<emailauthn-user-button show-email="" placement="top-start" after-sign-out-url="/">' +
        '<a slot="menu" href="/account">Account</a></emailauthn-user-button>' +
        '<emailauthn-user-profile layout="bare" sections="email two-step sessions"' +
        ' redirect-uri="https://app.example.com/account" no-link-landing=""><div slot="captcha"></div></emailauthn-user-profile>' +
        '<emailauthn-user-profile base-url="https://auth.example.com/api" publishable-key="ea_pk_other">' +
        '<div slot="captcha"></div></emailauthn-user-profile>',
    );
  });
});

describe("the provider", () => {
  function Client({ seen }: { seen: unknown[] }): ReactNode {
    seen.push(useEmailauthn());
    return null;
  }

  test("gives the client for its options, the same one as createEmailauthn's", () => {
    const seen: unknown[] = [];
    render(h(Client, { seen }), h(Client, { seen }));
    expect(seen).toEqual([createEmailauthn(options), createEmailauthn(options)]);
    expect(seen[0]).toBe(seen[1]);
  });

  test("gives the client it is handed", () => {
    const client = createEmailauthn({ ...options, storageKey: "other", storage: "memory" });
    const seen: unknown[] = [];
    renderToString(h(EmailauthnProvider, { client }, h(Client, { seen })));
    expect(seen).toEqual([client]);
    expect(client).not.toBe(createEmailauthn(options));
  });

  test("a hook with no provider above it says so", () => {
    expect(() => renderToString(h(Probe))).toThrow("No <EmailauthnProvider> is above this component.");
  });

  test("an element with no provider renders, and takes its client from its own props or configure()", () => {
    expect(renderToString(h(UserButton, options))).toBe(
      '<emailauthn-user-button base-url="https://auth.example.com/api" publishable-key="ea_pk_test">' +
        "</emailauthn-user-button>",
    );
    expect(renderToString(h(UserButton))).toBe("<emailauthn-user-button></emailauthn-user-button>");
  });
});
