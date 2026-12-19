import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";

import type { Page } from "@playwright/test";

import { admin } from "./api";
import { openDialog, openPage } from "./pages";
import { createUser } from "./scratch";
import { dialog, drawer, expect, NOW, section, test, type Scratch } from "./shots";

const PORT = 3000;
const PATH = "/webhooks/emailauthn";
const SECRET_BODY = "(?<=whsec_)[A-Za-z0-9_-]+";
const INSIDE = -1;

async function receiver(): Promise<{ server: Server; port: number }> {
  const server = createServer((request, response) => {
    request.resume();
    request.on("end", () => {
      response.writeHead(200, { "Content-Type": "application/json" });
      response.end('{"received":true}');
    });
  });
  await new Promise<void>((done) => server.listen(0, done));
  return { server, port: (server.address() as AddressInfo).port };
}

async function fitDrawer(page: Page) {
  const box = await page.locator("wa-drawer[open] wa-card").boundingBox();
  await page.setViewportSize({ width: 1280, height: Math.ceil(box!.y + box!.height) + 32 });
}

type Delivery = { state: string; requestBody: string };

async function delivered(scratch: Scratch, endpoint: string, count: number): Promise<Delivery[]> {
  let deliveries: Delivery[] = [];
  await expect
    .poll(
      async () => {
        ({ deliveries = [] } = await admin<{ deliveries?: Delivery[] }>(
          scratch.admin,
          "WebhookService/ListWebhookDeliveries",
          { parent: endpoint },
        ));
        return deliveries.map((delivery) => delivery.state);
      },
      { timeout: 30_000 },
    )
    .toEqual(Array(count).fill("WEBHOOK_DELIVERY_STATE_SUCCEEDED"));
  return deliveries;
}

function fraction(time: string): string {
  return time.replace(/(?:\.(\d+))?Z$/, (_, digits: string = "") => `.${digits.padEnd(9, "0")}`);
}

function pinnedTimes(body: string): [string, string][] {
  const times = [...new Set(body.match(/\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?Z/g) ?? [])];
  times.sort((a, b) => fraction(a).localeCompare(fraction(b)));
  return times.map((time, i) => [
    time,
    new Date(NOW.getTime() - 6000 + i).toISOString().replace("Z", "418Z"),
  ]);
}

test("the endpoints, a new one and its secret, and its deliveries", async ({
  page,
  scratch,
  shoot,
}) => {
  const { server, port } = await receiver();
  const replace: [string, string][] = [[`localhost:${port}`, `localhost:${PORT}`]];
  try {
    await admin(scratch.admin, "WebhookService/CreateWebhookEndpoint", {
      parent: scratch.name,
      webhookEndpoint: {
        uri: "https://staging.acme.example.com/webhooks/emailauthn",
        disabled: true,
      },
    });
    await openPage(page, scratch.path("/webhooks"));
    await page.getByRole("button", { name: "New endpoint" }).first().click();
    const form = openDialog(page);
    await form.getByRole("textbox", { name: "URL" }).fill(`http://localhost:${port}${PATH}`);
    await form.getByRole("combobox", { name: "Events" }).click();
    for (const label of ["User created", "User deleted", "Refresh token reuse detected"]) {
      await page.getByRole("option", { name: label }).click();
    }
    await page.keyboard.press("Escape");
    await expect(page.getByRole("listbox")).toBeHidden();
    await shoot(dialog(page), "integrate/webhooks/new-endpoint", { replace, pad: INSIDE });

    await form.getByRole("button", { name: "Create endpoint" }).click();
    await expect(
      page.getByRole("heading", { name: "Your endpoint's signing secret" }),
    ).toBeVisible();
    await expect(openDialog(page)).toHaveCount(1);
    await shoot(dialog(page), "integrate/webhooks/signing-secret", {
      patterns: [SECRET_BODY],
      pad: INSIDE,
    });
    await openDialog(page).getByRole("button", { name: "I have copied it" }).click();
    await expect(openDialog(page)).toHaveCount(0);

    const list = section(page, "Endpoints");
    await expect(list.getByRole("row")).toHaveCount(3);
    await shoot(list, "integrate/webhooks/endpoints", { replace });

    const { webhookEndpoints } = await admin<{ webhookEndpoints: { name: string; uri: string }[] }>(
      scratch.admin,
      "WebhookService/ListWebhookEndpoints",
      { parent: scratch.name },
    );
    const endpoint = webhookEndpoints.find((e) => e.uri.includes(`:${port}`))!.name;
    await createUser(scratch, { email: "ada@example.com" });
    const grace = await createUser(scratch, { email: "grace@example.com" });
    await admin(scratch.admin, "ProjectUserService/DeleteProjectUser", { name: grace.name });
    await delivered(scratch, endpoint, 3);

    await list
      .getByRole("row")
      .filter({ hasText: "localhost" })
      .getByRole("button", { name: "Deliveries" })
      .click();
    const panel = page.locator("wa-drawer[open]");
    await panel.getByRole("button", { name: "Send test event" }).click();
    const deliveries = await delivered(scratch, endpoint, 4);
    await expect(panel.getByRole("row")).toHaveCount(5);
    await expect(panel.getByText("Refreshing every few seconds")).toBeHidden();
    await expect(panel.getByText("Pending")).toHaveCount(0);
    await fitDrawer(page);
    await shoot(drawer(page), "integrate/webhooks/deliveries", { replace, pad: 0 });

    await panel.getByRole("button", { name: "user.created" }).last().click();
    await expect(panel.getByRole("heading", { name: "Request body" })).toBeVisible();
    await page.setViewportSize({ width: 1280, height: 900 });
    await fitDrawer(page);
    await shoot(drawer(page), "integrate/webhooks/delivery", {
      replace: [...replace, ...pinnedTimes(deliveries.at(-1)!.requestBody)],
      pad: 0,
    });
  } finally {
    server.close();
  }
});
