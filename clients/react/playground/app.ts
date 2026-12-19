import { type ReactNode, StrictMode, createElement as h, useState } from "react";

import {
  EmailauthnProvider,
  SignIn,
  SignedIn,
  SignedOut,
  UserButton,
  UserProfile,
  useSession,
  useUser,
} from "../src/index.js";

function Status(): ReactNode {
  const session = useSession();
  const user = useUser();
  return h("p", { id: "status" }, `${session.status} ${user?.email ?? "nobody"}`);
}

/** Every export of the package on one page, in StrictMode, the same on a server and in a browser. */
export function App(): ReactNode {
  const [log, setLog] = useState<string[]>([]);
  const [locale, setLocale] = useState<string | undefined>(undefined);
  const [product, setProduct] = useState("Acme");
  const [renders, setRenders] = useState(0);
  const note = (line: string) => setLog((lines) => [...lines, line]);
  return h(
    StrictMode,
    null,
    h(
      EmailauthnProvider,
      { baseUrl: "http://localhost:5196/api", publishableKey: "ea_pk_playground" },
      h(
        "header",
        null,
        h(SignedIn, null, h("strong", null, "Members")),
        h(SignedOut, null, h("strong", null, "Guests")),
        h(
          UserButton,
          { showEmail: true, onSignOut: () => note("signed out") },
          h("a", { slot: "menu", href: "#account" }, "Account"),
        ),
      ),
      h(
        "main",
        null,
        h(Status),
        h(
          SignIn,
          {
            productName: product,
            locale,
            strings: { emailIntro: "Welcome. We email you a code." },
            className: "sign-in",
            onSignIn: (completion) => note(`signed in ${completion.user.email}`),
            onStep: (step) => note(`step ${step}`),
            onError: (error) => note(`error ${error.reason}`),
          },
          h("span", { slot: "footer" }, "Terms apply."),
        ),
        h(UserProfile, {
          sections: ["email", "session"],
          onChange: (section) => note(`changed ${section}`),
          onError: (error) => note(`refused ${error.reason}`),
        }),
        h("button", { type: "button", onClick: () => setLocale("de") }, "Deutsch"),
        h("button", { type: "button", onClick: () => setProduct("Globex") }, "Rename"),
        h("button", { type: "button", onClick: () => setRenders(renders + 1) }, `Rendered ${renders}`),
        h("ol", { id: "log" }, ...log.map((line) => h("li", null, line))),
      ),
    ),
  );
}
