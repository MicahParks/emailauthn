import { expect, test } from "@playwright/test";

import { patchAnswer } from "./pages";

test("the address step words its button from how this instance signs accounts in", async ({
  page,
}) => {
  let firstFactors = ["AUTH_FACTOR_EMAIL_CODE"];
  let emailPreset = "EMAIL_PRESET_CODE_ONLY";
  await patchAnswer(page, "InstanceService/GetInstance", (body) => {
    const instance = { ...body.instance };
    delete instance.localMode;
    instance.signInConfig = { ...instance.signInConfig, firstFactors, emailPreset };
    return { instance };
  });
  await page.goto("/login");
  await expect(page.getByRole("button", { name: "Email me a code" })).toBeVisible();
  await expect(page.getByText("To this EmailAuthn instance.")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();

  firstFactors = ["AUTH_FACTOR_EMAIL_LINK"];
  emailPreset = "EMAIL_PRESET_LINK_ONLY";
  await page.reload();
  await expect(page.getByRole("button", { name: "Email me a link" })).toBeVisible();

  firstFactors = ["AUTH_FACTOR_PASSWORD", "AUTH_FACTOR_EMAIL_CODE"];
  await page.reload();
  await expect(page.getByRole("button", { name: "Continue", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Email me/ })).toHaveCount(0);
});
