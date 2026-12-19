import type { SocialIdentity } from "../../core/wire.js";
import { h } from "../dom.js";
import { providerMark } from "../icons.js";
import { action, entry, listed, removal } from "./controls.js";

export const socialSection = listed<SocialIdentity[]>({
  id: "social",
  title: (text) => text.profileSocial,
  shown: ({ config }) => config.socialProviders.length > 0,
  load: ({ account }) => account.socialIdentities(),
  render: (context, identities) => {
    const { text, account, config } = context;
    return [
      h(
        "ul",
        { class: "list", part: "list" },
        ...config.socialProviders.map((provider) => {
          const name = provider.displayName || provider.id;
          const linked = identities.find((identity) => identity.provider === provider.id);
          return entry([providerMark(provider.kind), h("span", { class: "ellipsis" }, name)], linked?.email ?? "", [
            linked
              ? removal(text, text.disconnect, name, () =>
                  context.change(() => account.removeSocialIdentity(linked.name ?? ""), text.removed),
                )
              : action(text.connect, name, () => context.link(provider.id)).element,
          ]);
        }),
      ),
    ];
  },
});
