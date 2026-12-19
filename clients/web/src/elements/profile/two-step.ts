import { EmailauthnError } from "../../core/errors.js";
import { format } from "../../core/i18n/index.js";
import type { TotpEnrollment } from "../../core/wire.js";
import { type CodeInput, codeInput } from "../code-input.js";
import { h } from "../dom.js";
import { totpSetup } from "../enrollment.js";
import { button, field, form, paragraph, submitButton } from "../ui.js";
import type { ProfileSection } from "./context.js";
import { action, formActions, line, removal } from "./controls.js";

export const twoStepSection: ProfileSection = {
  id: "two-step",
  title: (text) => text.secondTitle,
  shown: ({ config, user }) =>
    (config.mfa !== "off" && config.secondFactors.includes("totp")) || user.credentials?.totpEnrolled === true,
  render: (context) => {
    const { text, account, user } = context;
    const has = user.credentials ?? {};
    const place = h("div", { class: "step" });
    const show = (setup: TotpEnrollment) => {
      const code: CodeInput = codeInput(6, { id: "profile-totp", name: "totp" }, () => code.invalid(false));
      const confirm = submitButton(text.totpConfirm, true);
      const cancel = button("link", text.cancel, () => {
        place.replaceChildren(begin.element);
        begin.element.focus();
      });
      const turnOn = async () => {
        try {
          return await account.confirmTotp(code.input.value);
        } catch (error) {
          if (EmailauthnError.from(error).reason === "TOTP_ENROLLMENT_EXPIRED") {
            const next = await account.beginTotp();
            if (next.secret) show(next);
          }
          throw error;
        }
      };
      place.replaceChildren(
        form(
          () => {
            if (code.input.value.length < 6) return;
            confirm.busy(true);
            void context
              .change(async () => {
                const codes = await turnOn();
                if (codes.length > 0) await context.showCodes(codes);
              }, text.changesSaved)
              .finally(() => {
                confirm.busy(false);
                code.clear();
              });
          },
          paragraph(text.totpSetupIntro),
          totpSetup(text, { secret: setup.secret ?? "", uri: setup.otpauthUri ?? "" }),
          field("profile-totp", text.totpConfirmLabel, code.element),
          formActions(confirm.element, cancel.element),
        ),
      );
      code.input.focus();
    };
    const begin = action(
      text.enrollTotp,
      "",
      async () => {
        const setup = await context.run(account.beginTotp);
        if (setup?.secret) show(setup);
      },
      "outline",
    );
    place.append(begin.element);
    return [
      has.totpEnrolled
        ? line(
            text.totpOn,
            removal(text, text.remove, text.totpOn, () => context.change(account.removeTotp, text.removed)),
          )
        : paragraph(text.totpOff, "quiet"),
      !has.totpEnrolled && place,
      has.mfaEnrolled &&
        line(
          format(text.recoveryCodesLeft, { count: String(has.recoveryCodesRemaining ?? 0) }),
          action(text.recoveryCodesNew, "", () =>
            context.change(async () => context.showCodes(await account.newRecoveryCodes()), text.changesSaved),
          ).element,
        ),
    ];
  },
};
