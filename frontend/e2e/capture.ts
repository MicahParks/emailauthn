import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";

import { expect, type Locator, type Page } from "@playwright/test";

import { REPO_ROOT } from "./api";

const DOCS = resolve(REPO_ROOT, "docs");
const QUALITY = 0.7;
const HIDDEN = "wa-toast { visibility: hidden !important; }";

export const SCHEMES = ["light", "dark"] as const;
export type Scheme = (typeof SCHEMES)[number];

export type Clip = { x: number; y: number; width: number; height: number };
export type Target = Page | Locator | Locator[];

export function isPage(target: Target): target is Page {
  return !Array.isArray(target) && !("boundingBox" in target);
}

export function targetPage(target: Target): Page {
  if (Array.isArray(target)) return target[0].page();
  return isPage(target) ? target : target.page();
}

export async function cropOf(page: Page, target: Target, pad: number): Promise<Clip> {
  const viewport = page.viewportSize()!;
  if (isPage(target)) return { x: 0, y: 0, width: viewport.width, height: viewport.height };
  const locators = Array.isArray(target) ? target : [target];
  await locators[0].scrollIntoViewIfNeeded();
  const boxes = await Promise.all(locators.map((locator) => locator.boundingBox()));
  if (boxes.some((box) => !box)) throw new Error("a shot's target is not visible");
  const left = Math.max(0, Math.floor(Math.min(...boxes.map((box) => box!.x)) - pad));
  const top = Math.max(0, Math.floor(Math.min(...boxes.map((box) => box!.y)) - pad));
  const right = Math.min(
    viewport.width,
    Math.ceil(Math.max(...boxes.map((b) => b!.x + b!.width)) + pad),
  );
  const bottom = Math.min(
    viewport.height,
    Math.ceil(Math.max(...boxes.map((b) => b!.y + b!.height)) + pad),
  );
  return { x: left, y: top, width: right - left, height: bottom - top };
}

export async function setScheme(page: Page, scheme: Scheme): Promise<void> {
  await page.emulateMedia({ colorScheme: scheme });
  await page.evaluate((dark) => {
    if (location.pathname.startsWith("/auth/")) return;
    const classes = document.documentElement.classList;
    classes.toggle("dark", dark);
    classes.toggle("wa-dark", dark);
    classes.toggle("wa-light", !dark);
  }, scheme === "dark");
}

export async function settle(page: Page, keepFocus = false): Promise<void> {
  await page.mouse.move(0, 0);
  await expect(page.locator("wa-skeleton:visible, wa-spinner:visible")).toHaveCount(0);
  await expect(page.locator('wa-toast-item[variant="danger"]')).toHaveCount(0);
  await page.evaluate(async (keep) => {
    await document.fonts.ready;
    if (!keep) {
      let active = document.activeElement as HTMLElement | null;
      while (active?.shadowRoot?.activeElement)
        active = active.shadowRoot.activeElement as HTMLElement;
      active?.blur();
    }
    const animations = [...document.getAnimations()];
    const walk = (root: Document | ShadowRoot) => {
      for (const element of root.querySelectorAll("*")) {
        if (element.shadowRoot) {
          animations.push(...element.shadowRoot.getAnimations());
          walk(element.shadowRoot);
        }
      }
    };
    walk(document);
    for (const animation of new Set(animations)) {
      if (animation.effect?.getComputedTiming().endTime !== Infinity) animation.finish();
    }
    await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  }, keepFocus);
}

export async function capture(page: Page, clip?: Clip): Promise<Buffer> {
  const options = { animations: "disabled", caret: "hide", scale: "css", style: HIDDEN } as const;
  return page.screenshot(clip ? { ...options, clip } : options);
}

export async function toWebp(page: Page, png: Buffer): Promise<Buffer> {
  const webp = await page.evaluate(
    async ({ data, quality }) => {
      const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
      const bitmap = await createImageBitmap(new Blob([bytes], { type: "image/png" }), {
        colorSpaceConversion: "none",
        premultiplyAlpha: "none",
      });
      const canvas = new OffscreenCanvas(bitmap.width, bitmap.height);
      canvas.getContext("2d")!.drawImage(bitmap, 0, 0);
      const blob = await canvas.convertToBlob({ type: "image/webp", quality });
      let out = "";
      for (const byte of new Uint8Array(await blob.arrayBuffer())) out += String.fromCharCode(byte);
      return btoa(out);
    },
    { data: png.toString("base64"), quality: QUALITY },
  );
  return Buffer.from(webp, "base64");
}

export function write(name: string, scheme: Scheme, image: Buffer): void {
  const file = resolve(DOCS, `${name}.${scheme}.webp`);
  if (existsSync(file) && readFileSync(file).equals(image)) return;
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, image);
}
