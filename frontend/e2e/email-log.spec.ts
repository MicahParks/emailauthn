import { productApi } from "./api";
import { openPage, trackErrors } from "./pages";
import { createUser, expect, test } from "./scratch";

test("a project without a provider keeps each email it would have sent, found by its recipient", async ({
  page,
  scratch,
}) => {
  const errors = trackErrors(page);
  const first = await createUser(scratch, "first");
  const second = await createUser(scratch, "second");
  const api = await productApi(scratch);
  for (const user of [first, second]) {
    await api.call("FlowService/CreateFlow", { intent: "FLOW_INTENT_SIGN_IN", email: user.email });
  }
  await api.dispose();

  await openPage(page, scratch.path("/emails"));
  const logged = page.getByRole("list", { name: "Captured emails" }).getByRole("button");
  await expect(logged).toHaveCount(2);
  await expect(logged.first()).toContainText(second.email);
  await expect(page.getByRole("article", { name: `Email to ${second.email}` })).toBeVisible();

  await page.evaluate(() => scrollTo(0, 100));
  await logged.nth(1).click();
  await expect(page.getByRole("article", { name: `Email to ${first.email}` })).toBeVisible();
  expect(await page.evaluate(() => scrollY)).toBe(100);

  await page.getByLabel("Recipient").fill(first.email.slice(0, 20));
  await expect(logged).toHaveCount(1);
  const preview = page.getByRole("article", { name: `Email to ${first.email}` });
  await expect(preview.getByText("Sign in, locale en.")).toBeVisible();
  await expect(preview.getByLabel("Copy code")).toBeVisible();

  await page.getByLabel("Recipient").fill("nobody@");
  await expect(page.getByRole("heading", { name: "No emails match" })).toBeVisible();
  expect(errors).toEqual([]);
});
