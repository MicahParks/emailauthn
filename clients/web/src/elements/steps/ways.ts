import type { FlowState } from "../../core/flow/machine.js";
import { format } from "../../core/i18n/index.js";
import { h } from "../dom.js";
import { icon, providerMark } from "../icons.js";
import { divider, wayButton } from "../ui.js";
import type { ViewHost } from "./view.js";

/**
 * The other ways in beside a typed credential: a passkey and the project's social providers, under a
 * divider when a form stands above them. Hidden when there is none.
 */
export function otherWays(
  host: ViewHost,
  ways: { passkey: (() => void) | null; passkeyLabel: string; social: ((provider: string) => void) | null },
  divided: boolean,
) {
  const { text, config } = host;
  let chosen = "";
  const passkey = ways.passkey ? wayButton(ways.passkeyLabel, ways.passkey, icon("key")) : null;
  const providers = (ways.social ? config.socialProviders : []).map((provider) => {
    const name = provider.displayName || provider.id;
    const way = wayButton(
      format(text.socialContinue, { provider: name }),
      () => {
        chosen = provider.id;
        ways.social?.(provider.id);
      },
      providerMark(provider.kind),
    );
    return { id: provider.id, way };
  });
  const element = h(
    "div",
    { class: "step", part: "ways" },
    divided ? divider(text.or) : null,
    passkey?.element,
    ...providers.map((provider) => provider.way.element),
  );
  const show = () => {
    element.hidden = (passkey?.element.hidden ?? true) && providers.length === 0;
  };
  show();
  return {
    element,
    /** Hides the passkey button where a field's autofill offers the passkey instead. */
    offerPasskey: (offered: boolean) => {
      if (passkey) passkey.element.hidden = !offered;
      show();
    },
    update: (state: FlowState) => {
      passkey?.busy(state.busy === "passkey");
      for (const provider of providers) provider.way.busy(state.busy === "social" && provider.id === chosen);
    },
  };
}
