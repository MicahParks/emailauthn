import type { Strings } from "../core/i18n/index.js";
import { qrCode } from "../core/qr.js";
import { h, qrImage } from "./dom.js";
import { type Button, type Region, button, region } from "./ui.js";

async function copyText(value: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(value);
    return true;
  } catch {
    return false;
  }
}

/** The region a copy button reports to: it takes no room until it has something to say. */
function copyStatus(): Region {
  const status = region("status");
  status.element.className = "tail";
  return status;
}

function copyButton(kind: "outline" | "link", text: Strings, value: string, status: Region): Button {
  return button(kind, text.copy, () => void copyText(value).then((copied) => status.set(copied ? text.copied : "")));
}

/** An authenticator app's key: the QR code to scan, and the key itself to type or copy. */
export function totpSetup(text: Strings, setup: { secret: string; uri: string }): HTMLElement {
  const status = copyStatus();
  const modules = setup.uri ? qrCode(setup.uri) : null;
  return h(
    "div",
    { class: "step" },
    modules ? qrImage(modules, text.totpQrLabel) : null,
    h(
      "div",
      { class: "field", part: "field" },
      h("p", { class: "label", part: "label" }, text.totpKeyLabel),
      h(
        "div",
        { class: "split" },
        h("code", { class: "key", part: "key" }, setup.secret.replace(/(.{4})(?=.)/g, "$1 ")),
        copyButton("link", text, setup.secret, status).element,
      ),
    ),
    status.element,
  );
}

/** Recovery codes with the two ways to keep them: copied, or as a file. */
export function recoveryCodes(text: Strings, codes: readonly string[]): HTMLElement {
  const status = copyStatus();
  const list = codes.join("\n");
  return h(
    "div",
    { class: "step" },
    h("ul", { class: "codes", part: "codes" }, ...codes.map((code) => h("li", {}, code))),
    h(
      "div",
      { class: "buttons", part: "actions" },
      copyButton("outline", text, list, status).element,
      h(
        "a",
        {
          class: "button outline",
          part: "button button-outline",
          download: "recovery-codes.txt",
          href: `data:text/plain;charset=utf-8,${encodeURIComponent(`${list}\n`)}`,
        },
        text.download,
      ),
    ),
    status.element,
  );
}
