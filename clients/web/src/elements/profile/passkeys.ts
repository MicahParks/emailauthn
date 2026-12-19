import { format } from "../../core/i18n/index.js";
import type { Passkey } from "../../core/wire.js";
import { h } from "../dom.js";
import { paragraph } from "../ui.js";
import { action, disclosed, entry, inputField, listed, removal, when } from "./controls.js";

export const passkeysSection = listed<Passkey[]>({
  id: "passkeys",
  title: (text) => text.profilePasskeys,
  shown: ({ config }) => config.passkeys.enabled,
  load: ({ account }) => account.passkeys(),
  render: (context, passkeys) => {
    const { text, locale, account } = context;
    const browser = context.passkeys;
    return [
      passkeys.length === 0
        ? paragraph(text.passkeysNone, "quiet")
        : h(
            "ul",
            { class: "list", part: "list" },
            ...passkeys.map((passkey) => {
              const name = passkey.name ?? "";
              const title = passkey.displayName ?? "";
              const added = when(passkey.createTime, locale);
              const used = when(passkey.lastUseTime, locale);
              const about = [
                added && format(text.addedOn, { date: added }),
                used && format(text.lastUsed, { date: used }),
              ];
              return entry([h("span", { class: "ellipsis" }, title)], about.filter(Boolean).join(" · "), [
                disclosed(text, { label: text.rename, subject: title, kind: "link" }, text.save, () => {
                  const renamed = inputField(`name-${name.split("/").at(-1)}`, text.passkeyNameLabel, {
                    type: "text",
                    maxlength: "64",
                    autocomplete: "off",
                    value: title,
                  });
                  return {
                    content: [renamed.element],
                    focus: renamed.input,
                    send: () =>
                      context.change(() => account.renamePasskey(name, renamed.input.value.trim()), text.changesSaved),
                  };
                }),
                removal(text, text.remove, title, () =>
                  context.change(() => account.removePasskey(name), text.removed),
                ),
              ]);
            }),
          ),
      browser &&
        action(
          text.enrollPasskey,
          "",
          () =>
            context.change(async () => {
              const codes = await account.addPasskey(browser);
              if (codes?.length) await context.showCodes(codes);
              return codes !== undefined;
            }, text.changesSaved),
          "outline",
        ).element,
    ];
  },
});
