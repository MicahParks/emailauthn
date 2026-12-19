import { createElement } from "react";
import { createRoot, hydrateRoot } from "react-dom/client";

import { App } from "./app.js";

const root = document.querySelector("#root")!;
if (root.hasChildNodes()) {
  hydrateRoot(root, createElement(App), {
    onRecoverableError: (error) => console.error("hydration:", error),
  });
} else {
  createRoot(root).render(createElement(App));
}
