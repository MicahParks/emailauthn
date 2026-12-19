import { readFileSync } from "node:fs";
import { expect, test } from "vitest";
import { pageFile, pagePath, readPages, slugify } from "../../docs/vite.mts";
import {
  DOCS_BUILD_WITH_AI_PATH,
  DOCS_QUICKSTART_PATH,
  DOCS_SELF_HOSTING_PATH,
  DOCS_WEBHOOK_SIGNATURE_PATH,
  PAGE_DOCS,
} from "./site";

const pages = new Map(
  readPages().flatMap((group) =>
    group.pages.map((page) => [
      pagePath(page.slug),
      readFileSync(new URL(`../../docs/${pageFile(page.slug)}`, import.meta.url), "utf8"),
    ]),
  ),
);

test("every docs link the app makes names a page and a heading on it", () => {
  const links = [
    ...Object.values(PAGE_DOCS),
    DOCS_QUICKSTART_PATH,
    DOCS_SELF_HOSTING_PATH,
    DOCS_BUILD_WITH_AI_PATH,
    DOCS_WEBHOOK_SIGNATURE_PATH,
  ];
  for (const link of links) {
    const [path, anchor] = link.split("#");
    const source = pages.get(path);
    expect(source, link).toBeDefined();
    if (!anchor) continue;
    const ids = [...(source ?? "").matchAll(/^#{2,3} (.+)$/gm)].map(([, text]) =>
      slugify(text.replaceAll("`", "")),
    );
    expect(ids, link).toContain(anchor);
  }
});
