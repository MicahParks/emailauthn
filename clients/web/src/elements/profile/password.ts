import { newPasswordField, passwordField } from "../ui.js";
import type { ProfileSection } from "./context.js";
import { disclosed, line, removal } from "./controls.js";

export const passwordSection: ProfileSection = {
  id: "password",
  title: (text) => text.profilePassword,
  shown: ({ config }) => config.password !== null,
  render: (context) => {
    const { text, account, config, user } = context;
    const set = user.credentials?.passwordSet === true;
    return [
      line(
        set ? text.passwordSet : text.passwordNone,
        set &&
          removal(text, text.remove, text.profilePassword, () => context.change(account.removePassword, text.removed)),
      ),
      disclosed(text, { label: set ? text.passwordChange : text.passwordCreate }, text.newPasswordSubmit, () => {
        const current = passwordField(text, {
          id: "current-password",
          label: text.currentPasswordLabel,
          autocomplete: "current-password",
        });
        const next = newPasswordField(text, config);
        return {
          content: [set && current.element, next.element],
          focus: set ? current.input : next.input,
          send: () =>
            context.change(
              () => account.setPassword(next.input.value, set ? current.input.value : undefined),
              text.changesSaved,
            ),
        };
      }),
    ];
  },
};
