import * as fs from "node:fs";
import * as path from "node:path";
import { remark } from "remark";
import remarkGfm from "remark-gfm";
import remarkMdx from "remark-mdx";
import { visit } from "unist-util-visit";

import { screenshotFiles } from "../../../docs/screenshots.mts";
import {
  SNIPPET_LANGUAGES,
  snippetFiles,
  SNIPPETS_DIR,
  stringAttribute,
} from "../../../docs/snippets.mts";
import { DOCS_DIR, outline } from "../../../docs/vite.mts";
import { loadPages, REPO, twinPath } from "./pages.mjs";
import { DESCRIPTION_LIMIT } from "./reference-common.mjs";

const build = path.resolve(REPO, "frontend/build/client");
const problems = [];
const warnings = [];

const pages = loadPages();
const byRoute = new Map(pages.map((page) => [page.route, page]));
const parser = remark().use(remarkMdx).use(remarkGfm);
const trees = new Map(pages.map((page) => [page.route, parser.parse(page.source)]));
const anchors = new Map(
  pages.map((page) => [
    page.route,
    new Set(outline(trees.get(page.route)).headings.map((h) => h.id)),
  ]),
);

const listed = new Set(pages.map((page) => page.file));
for (const entry of fs.readdirSync(DOCS_DIR, { recursive: true })) {
  const file = path.join("docs", entry);
  if (file.endsWith(".mdx") && !file.startsWith("docs/partials/") && !listed.has(file)) {
    problems.push(`${file} is not in docs/pages.json`);
  }
}
for (const page of pages) {
  for (const key of ["title", "description"]) {
    if (!page[key]) problems.push(`docs/pages.json: ${page.route} has no ${key}`);
  }
  if (page.description?.length > DESCRIPTION_LIMIT) {
    problems.push(
      `docs/pages.json: ${page.route}'s description is ${page.description.length} characters; a search result shows ${DESCRIPTION_LIMIT}`,
    );
  }
  if (/^# /m.test(page.source.replace(/```[\s\S]*?```/g, ""))) {
    problems.push(`${page.file}: a page starts at ##; its title comes from docs/pages.json`);
  }
}

const publishedSnippets = new Set(
  snippetFiles()
    .filter((file) => file.publish)
    .map((file) => `/${file.publish}`),
);
const publishedFiles = new Set([
  "/llms.txt",
  "/llms-full.txt",
  "/api/openapi.json",
  "/emailauthn-skill.tar.gz",
]);
const published = (pathname) =>
  publishedFiles.has(pathname) ||
  pathname === "/dashboard" ||
  pathname.startsWith("/dashboard/") ||
  (pathname.startsWith("/skills/emailauthn/") &&
    fs.existsSync(path.join(REPO, pathname.slice(1)))) ||
  publishedSnippets.has(pathname);

for (const page of pages) {
  for (const url of page.links) {
    if (url.startsWith("#")) {
      if (!anchors.get(page.route).has(url.slice(1))) {
        problems.push(`${page.file}: ${url} matches no ## or ### heading on the page`);
      }
      continue;
    }
    if (!url.startsWith("/")) {
      if (!/^(https:|mailto:)/.test(url)) {
        problems.push(
          `${page.file}: ${url} is neither an internal path nor an https or mailto link`,
        );
      }
      continue;
    }
    const [pathname, hash] = url.split("#");
    const route = pathname.replace(/\.md$/, "");
    const target = byRoute.get(route);
    if (!target) {
      if (!published(pathname))
        problems.push(`${page.file}: ${url} is neither a page nor a published file`);
      continue;
    }
    if (hash && !anchors.get(route).has(hash)) {
      problems.push(`${page.file}: ${url} matches no ## or ### heading on ${target.file}`);
    }
  }
}

for (const page of pages) {
  let fenced = false;
  page.source.split("\n").forEach((line, index) => {
    if (line.trimStart().startsWith("```")) fenced = !fenced;
    if (fenced || line.startsWith("import ") || line.startsWith("export ")) return;
    const prose = line.replace(/`[^`]*`/g, "").replace(/<!--.*?-->/g, "");
    if (/\bsimply\b/i.test(prose)) problems.push(`${page.file}:${index + 1}: "simply"`);
    if (/!(?!\[|=|-)/.test(prose.replace(/\{\/\*.*?\*\/\}/g, ""))) {
      problems.push(`${page.file}:${index + 1}: an exclamation mark`);
    }
  });
}

const LOWERCASE_NAME = /(?<![\w/.@-])emailauthn(?![\w/@-]|\.\w| setup\b)/;
for (const page of pages) {
  const prose = [page.title, page.description];
  visit(trees.get(page.route), "text", (node) => prose.push(node.value));
  for (const value of prose) {
    if (LOWERCASE_NAME.test(value)) {
      problems.push(`${page.file}: the product is EmailAuthn, not emailauthn, in "${value}"`);
    }
  }
}

const SCREENSHOT_BUDGET = 4 * 1024 * 1024;
const shown = new Set();
for (const page of pages) {
  visit(trees.get(page.route), "mdxJsxFlowElement", (node) => {
    if (node.name !== "Screenshot") return;
    const name = stringAttribute(node, "name");
    if (!name || !stringAttribute(node, "alt")) {
      problems.push(`${page.file}: <Screenshot /> needs a name and an alt`);
      return;
    }
    const files = screenshotFiles(path.join(REPO, page.file), name);
    if (!files.light) {
      problems.push(
        `${page.file}: <Screenshot name="${name}" /> has no picture; run just docs-shots`,
      );
    }
    for (const file of Object.values(files)) shown.add(file);
  });
}
let screenshotBytes = 0;
for (const entry of fs.readdirSync(DOCS_DIR, { recursive: true })) {
  if (!entry.endsWith(".webp")) continue;
  const file = path.join(DOCS_DIR, entry);
  screenshotBytes += fs.statSync(file).size;
  if (!shown.has(file)) problems.push(`docs/${entry} is on no page; show it or delete it`);
}
if (screenshotBytes > SCREENSHOT_BUDGET) {
  problems.push(
    `the docs' screenshots are ${screenshotBytes} bytes, over the ${SCREENSHOT_BUDGET} the binary carries; crop them`,
  );
}

const model = JSON.parse(fs.readFileSync(path.join(DOCS_DIR, "api.json"), "utf8"));
const catalog = byRoute.get("/docs/security/security-log")?.source ?? "";
for (const type of model.eventTypes) {
  if (!catalog.includes(`\`${type.header}\``)) {
    problems.push(`docs/security/security-log.mdx does not list the event type ${type.header}`);
  }
}

for (const name of fs.readdirSync(SNIPPETS_DIR).sort()) {
  const meta = JSON.parse(fs.readFileSync(path.join(SNIPPETS_DIR, name, "meta.json"), "utf8"));
  if (!meta.rpc || name.endsWith("-publishable")) continue;
  const missing = SNIPPET_LANGUAGES.filter(
    (language) => !fs.existsSync(path.join(SNIPPETS_DIR, name, language.file)),
  ).map((language) => language.title);
  if (missing.length > 0)
    warnings.push(`docs/snippets/${name} has no ${missing.join(", ")} sample`);
}

const skillLines = fs
  .readFileSync(path.join(REPO, "skills/emailauthn/SKILL.md"), "utf8")
  .split("\n").length;
if (skillLines > 200) {
  problems.push(
    `skills/emailauthn/SKILL.md is ${skillLines} lines; keep it under 200 and move detail into references`,
  );
}

const built = fs.existsSync(path.join(build, "docs/index.html"));
if (built) {
  for (const page of pages) {
    const expected = [`${page.route.slice(1)}/index.html`, twinPath(page.route).slice(1)];
    for (const file of expected) {
      if (!fs.existsSync(path.join(build, file)))
        problems.push(`build/client/${file} was not built`);
    }
  }
  for (const file of [
    "llms.txt",
    "llms-full.txt",
    "robots.txt",
    "emailauthn-skill.tar.gz",
    "skills/emailauthn/SKILL.md",
    ".well-known/agent-skills/index.json",
    ...[...publishedSnippets].map((pathname) => pathname.slice(1)),
  ]) {
    if (!fs.existsSync(path.join(build, file))) problems.push(`build/client/${file} was not built`);
  }
  const external = /(?:src|href)="(https?:)?\/\/[^"]+"/g;
  for (const file of fs.readdirSync(build, { recursive: true })) {
    if (file.endsWith(".html")) {
      const html = fs.readFileSync(path.join(build, file), "utf8");
      for (const tag of html.match(/<(?:script|link|img|iframe|source|video|audio)\b[^>]*>/g) ??
        []) {
        if (
          /^<link\b/.test(tag) &&
          !/rel="(?:stylesheet|preload|modulepreload|icon|preconnect|dns-prefetch)"/.test(tag)
        ) {
          continue;
        }
        for (const reference of tag.match(external) ?? []) {
          problems.push(`build/client/${file} loads a third-party resource: ${reference}`);
        }
      }
    } else if (file.endsWith(".css")) {
      const css = fs.readFileSync(path.join(build, file), "utf8");
      for (const reference of css.match(/(?:url\(|@import\s+)["']?(?:https?:)?\/\/[^)"'\s]+/g) ??
        []) {
        problems.push(`build/client/${file} loads a third-party resource: ${reference}`);
      }
    }
  }
}

for (const warning of warnings) console.warn(`docs check: warning: ${warning}`);
if (problems.length > 0) {
  console.error(problems.map((problem) => `docs check: ${problem}`).join("\n"));
  process.exit(1);
}
console.log(
  `docs check: ${pages.length} pages, ${pages.reduce((n, page) => n + page.links.length, 0)} links, ${shown.size} screenshots in ${Math.round(screenshotBytes / 1024)} KiB${built ? ", the build verified" : ""}`,
);
