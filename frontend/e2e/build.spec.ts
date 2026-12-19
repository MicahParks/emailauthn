import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";

import { expect, test, type Page } from "@playwright/test";

const docsPages = (
  JSON.parse(readFileSync(new URL("../../docs/pages.json", import.meta.url), "utf8")) as {
    group: string;
    pages: { slug: string; title: string }[];
  }[]
).flatMap((group) =>
  group.pages.map((page) => ({ ...page, path: page.slug ? `/docs/${page.slug}` : "/docs" })),
);

async function fetchText(page: Page, path: string) {
  const response = await page.request.get(path);
  expect(response.status()).toBe(200);
  return { type: response.headers()["content-type"], body: await response.text() };
}

test("every docs page is complete without JavaScript, unindexed, with a twin", async ({ page }) => {
  for (const docs of docsPages) {
    const response = await page.goto(docs.path);
    expect(response?.status(), docs.path).toBe(200);
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(docs.title);
    await expect(page.getByRole("navigation", { name: "Docs" }).first()).toBeAttached();
    await expect(page.locator('meta[name="robots"]')).toHaveAttribute("content", "noindex");
    const twin = await fetchText(page, `${docs.path}.md`);
    expect(twin.type).toBe("text/markdown; charset=utf-8");
    expect(twin.body.startsWith(`# ${docs.title}\n`), docs.path).toBe(true);
    const flat = twin.body.replaceAll("`", "");
    for (const heading of await page.locator("article h2").allTextContents()) {
      expect(flat, `${docs.path}: ${heading}`).toContain(`\n## ${heading.trim()}\n`);
    }
  }
});

test.describe("with JavaScript", () => {
  test.use({ javaScriptEnabled: true });

  for (const viewport of [
    { width: 1280, height: 720 },
    { width: 390, height: 844 },
  ]) {
    test(`a docs page holds still as its components load at ${viewport.width} px`, async ({
      page,
    }) => {
      await page.setViewportSize(viewport);
      let release = () => {};
      const painted = new Promise<void>((resolve) => (release = resolve));
      await page.route(/\.js$/, async (route) => {
        await painted;
        await route.continue();
      });
      await page.goto("/docs/quickstart", { waitUntil: "commit" });
      const heading = page.getByRole("heading", { level: 1 });
      await expect(heading).toBeInViewport();
      await page.waitForFunction(() => document.fonts.status === "loaded");
      const before = await heading.boundingBox();
      release();
      await page.waitForFunction(() => !document.querySelector(":not(:defined)"));
      expect(await heading.boundingBox()).toEqual(before);
    });
  }
});

test("llms.txt describes this instance and links every docs twin", async ({ page }) => {
  const llms = await fetchText(page, "/llms.txt");
  expect(llms.type).toBe("text/plain; charset=utf-8");
  expect(llms.body).toMatch(/^# EmailAuthn\n\n> \S/);
  expect(llms.body).toContain("This is a self-hosted EmailAuthn instance.");
  for (const docs of docsPages) expect(llms.body).toContain(`(${docs.path}.md)`);
});

test("robots.txt asks every crawler to stay out", async ({ page }) => {
  const robots = await fetchText(page, "/robots.txt");
  expect(robots.body).toBe("User-agent: *\nDisallow: /\n");
});

test("the skill installs from this host: its discovery index names the archive's digest", async ({
  page,
}) => {
  const index = await page.request.get("/.well-known/agent-skills/index.json");
  expect(index.status()).toBe(200);
  const { skills } = (await index.json()) as {
    skills: { name: string; url: string; digest: string }[];
  };
  expect(skills[0].name).toBe("emailauthn");
  const archive = await page.request.get(skills[0].url);
  expect(archive.status()).toBe(200);
  const digest = createHash("sha256")
    .update(await archive.body())
    .digest("hex");
  expect(skills[0].digest).toBe(`sha256:${digest}`);
  const entry = await fetchText(page, "/skills/emailauthn/SKILL.md");
  expect(entry.body).toMatch(/^---\nname: emailauthn\n/);
});

test("the hosted page names no vendor before JavaScript runs", async ({ page }) => {
  for (const path of ["/auth/login", "/auth/verify", "/auth/logout"]) {
    const response = await page.goto(path);
    expect(response?.status(), path).toBe(200);
    expect(JSON.stringify(response?.headers()), path).not.toMatch(/emailauthn/i);
    expect(await response?.text(), path).not.toMatch(/emailauthn/i);
    await expect(page).toHaveTitle("Sign in");
    await expect(page.locator('link[rel="icon"]')).toHaveAttribute("href", "/sign-in.svg");
  }
});
