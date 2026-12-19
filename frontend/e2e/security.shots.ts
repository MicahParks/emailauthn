import type { Page } from "@playwright/test";

import { admin, lastSegment, update } from "./api";
import { openPage, securityEvents } from "./pages";
import { createUser } from "./scratch";
import {
  dialog,
  drawer,
  expect,
  pinByRank,
  pinEmails,
  productApi,
  section,
  signInWithCode,
  test,
  type Rewrite,
  type Scratch,
} from "./shots";

const BROWSER =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36";
const ADA = "ada@example.com";
const GRACE = "grace@example.com";
const ADA_ORIGIN = { endUserIpAddress: "203.0.113.7", endUserAgent: BROWSER };
const GUESSER_ORIGIN = {
  endUserIpAddress: "198.51.100.23",
  endUserAgent: "python-requests/2.32.3",
};

test.use({ limits: "default" });

type Event = {
  name: string;
  type: string;
  createTime: string;
  project?: string;
  target?: { type?: string; label?: string };
};

async function scenario(scratch: Scratch) {
  await update(scratch, "signInPolicy", { passwordEnabled: true });
  const api = await productApi(scratch, "Backend");
  const users: Record<string, string> = {};
  for (const email of [ADA, GRACE]) users[email] = (await createUser(scratch, { email })).name;
  await api.call("PasswordService/SetUserPassword", {
    user: users[GRACE],
    password: "violet-anchor-meadow-71",
  });
  await signInWithCode(scratch, api, ADA, ADA_ORIGIN);
  const { flow } = await api.call<{ flow: { name: string } }>("FlowService/CreateFlow", {
    intent: "FLOW_INTENT_SIGN_IN",
    email: GRACE,
    ...GUESSER_ORIGIN,
  });
  for (let guess = 1; guess <= 6; guess++) {
    await expect(
      api.call("FlowService/AdvanceFlow", {
        name: flow.name,
        input: { password: `guess-${guess}` },
        ...GUESSER_ORIGIN,
      }),
    ).rejects.toThrow(/PASSWORD_INCORRECT|password is not right/);
  }
  await api.dispose();
  return users;
}

async function projectEvents(scratch: Scratch): Promise<Event[]> {
  const { events } = await admin<{ events?: Event[] }>(
    scratch.admin,
    "SecurityEventService/ListSecurityEvents",
    { parent: scratch.name, pageSize: 500 },
  );
  return events ?? [];
}

async function pinEvents(scratch: Scratch, rewrite: Rewrite): Promise<number> {
  const events = await projectEvents(scratch);
  const pin = pinByRank<Event>(events);
  rewrite("SecurityEventService/ListSecurityEvents", (body) => ({
    ...body,
    events: (body.events ?? []).filter((event: Event) => event.project === scratch.name).map(pin),
  }));
  rewrite("SecurityEventService/GetSecurityEvent", (body) => ({ ...body, event: pin(body.event) }));
  return events.length;
}

function filterRow(page: Page, label: string) {
  return page
    .locator("div.flex-wrap")
    .filter({ has: page.getByRole("combobox", { name: label, exact: true }) })
    .last();
}

test("the Security page, its filters, an event, the Export menu, and a user's events", async ({
  page,
  scratch,
  shoot,
  rewrite,
}) => {
  const users = await scenario(scratch);
  const count = await pinEvents(scratch, rewrite);

  await openPage(page, scratch.path("/security"));
  await expect(securityEvents(page)).toHaveCount(count);
  await shoot(
    [page.getByRole("heading", { level: 1 }), securityEvents(page).nth(5)],
    "security/security-log/page",
    { pad: 16 },
  );

  await page.getByRole("button", { name: "More filters" }).click();
  await expect(page.getByRole("textbox", { name: "IP address" })).toBeVisible();
  await shoot(
    [filterRow(page, "Event"), filterRow(page, "Actor")],
    "security/security-log/more-filters",
  );
  await page.getByRole("button", { name: "More filters" }).click();

  await page.getByRole("button", { name: "Export" }).click();
  const json = page.getByRole("menuitem", { name: /^JSON lines/ });
  await expect(json).toBeVisible();
  await shoot(
    [page.getByRole("heading", { level: 1 }), json],
    "security/export-and-streaming/export",
    { pad: 16 },
  );
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: /^Sign-in succeeded.*open details$/ }).click();
  await expect(page.locator("wa-drawer[open]")).toContainText("sign_in.succeeded");
  await shoot(drawer(page), "security/security-log/event", { pad: 0 });

  await openPage(page, scratch.path(`/users/${lastSegment(users[ADA])}`));
  const recent = section(page, "Recent events");
  await expect(recent.locator("tbody tr").first()).toBeVisible();
  await shoot(recent, "security/security-log/recent-events");

  await page.getByRole("button", { name: "Delete user" }).click();
  const redact = page.getByRole("checkbox", { name: "Also redact them in the security log" });
  await redact.focus();
  await redact.press("Space");
  await expect(redact).toBeChecked();
  await shoot(dialog(page), "security/security-log/delete-user", { pad: 0 });
  await page.getByRole("button", { name: "Cancel" }).click();
});

test("Instance > Security lists every project's events", async ({
  page,
  scratch,
  shoot,
  rewrite,
}) => {
  await scenario(scratch);
  const count = await pinEvents(scratch, rewrite);
  await page.route("**/emailauthn.admin.v1.SecurityEventService/ListSecurityEvents", (route) => {
    const body = route.request().postDataJSON();
    return route.fallback({
      postData: JSON.stringify({
        ...body,
        parent: body.parent === "projects/-" ? scratch.name : body.parent,
      }),
    });
  });
  await openPage(page, "/dashboard/security?scope=projects");
  await expect(page.getByRole("columnheader", { name: "Project" })).toBeVisible();
  await expect(securityEvents(page)).toHaveCount(count);
  await shoot(
    [page.getByRole("heading", { level: 1 }), securityEvents(page).nth(3)],
    "security/security-log/instance",
    { pad: 16 },
  );
});

test("the Abuse rules page, and a lockout in the Security page", async ({
  page,
  scratch,
  shoot,
  rewrite,
}) => {
  await scenario(scratch);
  await pinEvents(scratch, rewrite);
  await openPage(page, scratch.path("/abuse"));
  await shoot(section(page, "Rate limits"), "security/abuse-protection/rules");

  await openPage(page, scratch.path("/security?types=sign_in.locked"));
  await expect(securityEvents(page)).toHaveCount(1);
  await shoot(
    [page.getByRole("heading", { level: 1 }), securityEvents(page).first()],
    "security/abuse-protection/locked",
    { pad: 16 },
  );
});

test("the Notices switches, and a new-device notice in the email log", async ({
  page,
  scratch,
  shoot,
  rewrite,
}) => {
  await openPage(page, scratch.path("/sign-in"));
  await shoot(section(page, "Notices"), "security/notices/switches");

  await update(scratch, "signInPolicy", { newDeviceNotices: true });
  await createUser(scratch, { email: ADA });
  const api = await productApi(scratch, "Backend");
  await signInWithCode(scratch, api, ADA, ADA_ORIGIN);
  await api.dispose();
  const { emailMessages } = await admin<{
    emailMessages: { name: string; purpose: string; createTime: string }[];
  }>(scratch.admin, "EmailMessageService/ListEmailMessages", { parent: scratch.name });
  const notice = emailMessages.find((email) => email.purpose === "EMAIL_PURPOSE_SECURITY_NOTICE");
  expect(notice).toBeDefined();
  const { emailMessage } = await admin<{ emailMessage: { text: string } }>(
    scratch.admin,
    "EmailMessageService/GetEmailMessage",
    { name: notice!.name },
  );
  const when = /When: (\d{4}-\d\d-\d\d \d\d:\d\d UTC)/.exec(emailMessage.text)?.[1] ?? "";
  expect(when).not.toBe("");
  pinEmails(
    rewrite,
    ["EmailMessageService/ListEmailMessages", "EmailMessageService/GetEmailMessage"],
    emailMessages,
  );

  await openPage(page, scratch.path(`/emails?message=${lastSegment(notice!.name)}`));
  const frame = page.getByTitle(/^Rendered email: New sign-in/);
  await expect(frame).toBeVisible();
  await shoot(frame, "security/notices/new-device", {
    pad: 0,
    replace: [[when, "2026-12-01 15:04 UTC"]],
  });
});
