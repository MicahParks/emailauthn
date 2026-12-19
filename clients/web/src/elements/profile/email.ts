import { h } from "../dom.js";
import type { ProfileContext, ProfileSection } from "./context.js";
import { action, badge, disclosed, entry, inputField, removal } from "./controls.js";

export const emailSection: ProfileSection = {
  id: "email",
  title: (text, config) => (config.oneEmailPerUser ? text.emailLabel : text.profileEmail),
  render: (context) => {
    const { text, account, config, user, me, limited } = context;
    const emails = user.emails?.length
      ? user.emails
      : [{ name: "", address: me.email, primary: true, ...(me.emailVerified && { verifyTime: "-" }) }];
    return [
      h(
        "ul",
        { class: "list", part: "list" },
        ...emails.map((email) => {
          const address = email.address ?? "";
          const verified = Boolean(email.verifyTime);
          return entry(
            [
              h("span", { class: "ellipsis", part: "email" }, address),
              email.primary && !config.oneEmailPerUser && badge(text.primary),
              badge(verified ? text.profileVerified : text.unverified, verified ? "good" : "plain"),
            ],
            "",
            limited
              ? []
              : [
                  !verified &&
                    action(text.verify, address, () =>
                      context.change(() => context.proveEmail("FLOW_INTENT_VERIFY_EMAIL", address), text.changesSaved),
                    ).element,
                  verified &&
                    !email.primary &&
                    action(text.makePrimary, address, () =>
                      context.change(
                        () => newPrimary(context, () => account.makeEmailPrimary(email.name ?? "")),
                        text.changesSaved,
                      ),
                    ).element,
                  !email.primary &&
                    removal(text, text.remove, address, () =>
                      context.change(() => account.removeEmail(email.name ?? ""), text.removed),
                    ),
                ],
          );
        }),
      ),
      !limited &&
        disclosed(text, { label: config.oneEmailPerUser ? text.emailChange : text.emailAdd }, text.continue, () => {
          const address = inputField("new-email", text.emailAddLabel, {
            type: "email",
            autocomplete: "email",
            inputmode: "email",
            autocapitalize: "none",
            spellcheck: "false",
          });
          const prove = () => {
            const value = address.input.value.trim();
            return config.oneEmailPerUser
              ? newPrimary(context, () => context.proveEmail("FLOW_INTENT_CHANGE_EMAIL", value))
              : context.proveEmail("FLOW_INTENT_VERIFY_EMAIL", value);
          };
          return {
            content: [address.element],
            focus: address.input,
            send: () => context.change(prove, text.changesSaved),
          };
        }),
    ];
  },
};

/** Changes the primary address, then refreshes the session, whose user and token still carry the old one. */
async function newPrimary(context: ProfileContext, change: () => Promise<unknown>): Promise<unknown> {
  const done = await change();
  if (done !== false) await context.session.refresh().catch(() => undefined);
  return done;
}
