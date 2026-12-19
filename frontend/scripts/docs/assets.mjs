import { createHash } from "node:crypto";
import * as fs from "node:fs";
import * as path from "node:path";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";

import { readSnippet, SNIPPET_LANGUAGES, snippetFiles } from "../../../docs/snippets.mts";
import { DOCS_DIR } from "../../../docs/vite.mts";
import { loadPages, REPO, SITE_URL, toMarkdown, twinPath } from "./pages.mjs";

const SKILL_DIR = path.join(REPO, "skills/emailauthn");
const REFERENCES_DIR = path.join(SKILL_DIR, "references");
const EMBEDDED_DIR = path.join(REPO, "internal/mcpserver/docs");
const EMBEDDED_SCHEME = "emailauthn://docs/";
const GENERATED_NOTE =
  "<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->";

export const DOCS_DESCRIPTION =
  "A self-hosted identity provider that keeps your users in your own PostgreSQL: email codes and links, passwords, passkeys, social sign-in, and multi-factor authentication, with drop-in sign-in components, seven SDKs, an OpenID Connect provider, a management API, and a security log. Runs as a single image beside PostgreSQL.";

export const SDKS = SNIPPET_LANGUAGES.filter((language) => language.file !== "curl.sh").map(
  (language) => language.title,
);

export function listOf(items, conjunction) {
  if (items.length === 1) return items[0];
  return `${items.slice(0, -1).join(", ")}${items.length > 2 ? "," : ""} ${conjunction} ${items.at(-1)}`;
}

export function fieldLabels(field) {
  const labels = [field.repeated ? `list of ${field.type}` : field.type];
  if (field.required) labels.push("required");
  if (field.outputOnly) labels.push("output only");
  if (field.oneof) labels.push(`one of ${field.oneof}`);
  return labels;
}

function write(file, content) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, content);
}

function demote(markdown) {
  let fenced = false;
  return markdown
    .split("\n")
    .map((line) => {
      if (line.startsWith("```")) fenced = !fenced;
      return !fenced && /^#{1,5} /.test(line) ? `#${line}` : line;
    })
    .join("\n");
}

function section(markdown, heading) {
  const lines = markdown.split("\n");
  const start = lines.indexOf(`## ${heading}`);
  if (start === -1)
    throw new Error(`docs assets: no "## ${heading}" section to copy into the skill`);
  let end = lines.findIndex((line, i) => i > start && line.startsWith("## "));
  if (end === -1) end = lines.length;
  return lines
    .slice(start + 1, end)
    .join("\n")
    .trim();
}

function render(origin) {
  const pages = loadPages();
  const routes = new Set(pages.map((page) => page.route));
  const markdown = new Map(
    pages.map((page) => [page.route, toMarkdown(page.tree, routes, origin)]),
  );
  const groups = [];
  for (const page of pages) {
    const group = groups.at(-1)?.title === page.group ? groups.at(-1) : null;
    if (group) group.pages.push(page);
    else groups.push({ title: page.group, pages: [page] });
  }
  return { pages, markdown, groups };
}

const LANGUAGE_SNIPPETS = [
  "create-flow",
  "advance-flow",
  "verify-email-link",
  "authenticate-session",
  "verify-access-token",
  "refresh-session",
  "revoke-session",
  "create-flow-publishable",
  "verify-email-link-publishable",
  "handle-error",
  "verify-webhook",
];

function quickstart(markdown, language) {
  const out = [];
  if (language.file === "curl.sh") {
    out.push(
      `For a language with no SDK. ${listOf(SDKS, "and")} have one; use it, from that language's quickstart. Every method is \`POST {base}/emailauthn.v1.{Service}/{Method}\` with a JSON body, \`Content-Type: application/json\`, and \`Authorization: Bearer <API key>\`. \`{base}\` is the instance's public URL plus \`/api\`.`,
    );
  } else {
    out.push(
      section(markdown.get("/docs/sdks"), language.title)
        .replace(/\*\*First call\*\*[\s\S]*?```[\s\S]*?```\n?/, "")
        .trim(),
    );
  }
  for (const name of LANGUAGE_SNIPPETS) {
    const snippet = readSnippet(name);
    const tab = snippet.tabs.find((t) => t.file === language.file);
    if (!tab) continue;
    out.push("", `## ${snippet.meta.title}`, "");
    if (snippet.meta.rpc) {
      out.push(
        `\`${snippet.meta.rpc}\`, ${snippet.meta.key === "publishable" ? "secret or publishable key" : "secret key"}.`,
        "",
      );
    }
    out.push("```" + tab.lang, tab.code, "```");
    if (snippet.response) out.push("", "Response:", "", "```json", snippet.response, "```");
  }
  return out.join("\n");
}

function apiSummary() {
  const model = JSON.parse(fs.readFileSync(path.join(DOCS_DIR, "api.json"), "utf8"));
  const message = (name) => model.messages.find((m) => m.name === name);
  const fields = (name) =>
    message(name).fields.map(
      (f) =>
        `- \`${f.jsonName}\` (${fieldLabels(f).join(", ")})${f.description ? `: ${f.description}` : ""}`,
    );
  const out = [
    `The SDKs (${SDKS.join(", ")}) wrap these methods; use one where the language has one. Over HTTP, the API is Connect RPC: call \`POST {base}/emailauthn.v1.{Service}/{Method}\` with \`Content-Type: application/json\` and \`Authorization: Bearer <API key>\`; \`{base}\` is the instance's public URL plus \`/api\`. JSON field names are lowerCamelCase, enum values are their names, timestamps are RFC 3339 strings, and a FieldMask is a comma-separated string of lowerCamelCase paths. Full reference: ${SITE_URL}${twinPath("/docs/reference")}. OpenAPI 3.1, for tools that import it: \`{base}/openapi.json\`.`,
  ];
  for (const service of model.services) {
    out.push("", `## ${service.name}`, "", service.description);
    for (const method of service.methods) {
      const request = fields(method.request);
      const response = fields(method.response);
      out.push(
        "",
        `### ${method.name}`,
        "",
        `\`POST ${method.procedure}\`. ${method.accepts} ${method.description}`,
        "",
        "Request:",
        "",
        ...(request.length ? request : ["- no fields"]),
        "",
        "Response:",
        "",
        ...(response.length ? response : ["- no fields"]),
      );
    }
  }
  out.push("", "## Messages");
  for (const m of model.messages.filter((m) => !m.rpc)) {
    out.push("", `### ${m.name}`, "", m.description, "", ...fields(m.name));
  }
  out.push("", "## Enums");
  for (const e of model.enums.filter((e) => e.name !== "ErrorReason" && e.name !== "EventType")) {
    out.push("", `### ${e.name}`, "");
    if (e.description) out.push(e.description, "");
    out.push(...e.values.map((v) => `- \`${v.name}\`${v.description ? `: ${v.description}` : ""}`));
  }
  return out.join("\n");
}

export function generate() {
  const { pages, markdown, groups } = render(SITE_URL);
  const body = (route) =>
    markdown
      .get(route)
      .replace(/^# .*\n/, "")
      .trim();
  const reference = (name, title, content) => [
    name,
    `${GENERATED_NOTE}\n\n# ${title}\n\n${content.trim()}\n`,
  ];
  const pagesOf = (routes) =>
    routes.map((route) => demote(markdown.get(route)).trim()).join("\n\n");
  const groupPages = (title) =>
    pagesOf(groups.find((group) => group.title === title).pages.map((page) => page.route));
  const references = [
    reference("api.md", "EmailAuthn API summary", apiSummary()),
    reference("errors.md", "EmailAuthn errors", body("/docs/reference/errors")),
    reference(
      "webhooks.md",
      "EmailAuthn webhooks",
      `${body("/docs/integrate/webhooks")}\n\n${demote(markdown.get("/docs/reference/events"))}`,
    ),
    reference(
      "components.md",
      "EmailAuthn drop-in components",
      pagesOf([
        "/docs/integrate/components",
        "/docs/integrate/theming",
        "/docs/integrate/custom-backend",
      ]),
    ),
    reference("sign-in-methods.md", "EmailAuthn sign-in methods", groupPages("Sign-in methods")),
    reference(
      "openid-connect.md",
      "EmailAuthn as an OpenID Connect provider",
      pagesOf(["/docs/integrate/openid-connect", "/docs/integrate/openid-connect/troubleshooting"]),
    ),
    reference(
      "management.md",
      "Managing EmailAuthn from code",
      pagesOf([
        "/docs/manage/management-api",
        "/docs/manage/terraform",
        "/docs/self-hosting/bootstrap-token",
      ]),
    ),
    reference("self-hosting.md", "Self-hosting EmailAuthn", groupPages("Self-hosting")),
    ...SNIPPET_LANGUAGES.map((language) =>
      reference(
        `quickstart-${language.file.split(".")[0]}.md`,
        `EmailAuthn with ${language.title}`,
        quickstart(markdown, language),
      ),
    ),
  ];
  fs.rmSync(REFERENCES_DIR, { recursive: true, force: true });
  for (const [name, content] of references) write(path.join(REFERENCES_DIR, name), content);

  const escaped = SITE_URL.replaceAll(".", "\\.");
  const toScheme = (text) =>
    text
      .replace(new RegExp(`${escaped}/docs\\.md`, "g"), `${EMBEDDED_SCHEME}index.md`)
      .replace(new RegExp(`${escaped}/docs/([^\\s)#]+\\.md)`, "g"), `${EMBEDDED_SCHEME}$1`);
  fs.rmSync(EMBEDDED_DIR, { recursive: true, force: true });
  const embedded = pages.map((page) => {
    const file = page.slug ? `${page.slug}.md` : "index.md";
    write(path.join(EMBEDDED_DIR, file), toScheme(markdown.get(page.route)));
    return { path: file, title: page.title, description: page.description };
  });
  write(path.join(EMBEDDED_DIR, "index.json"), JSON.stringify(embedded, null, 2) + "\n");
  console.log(
    `docs assets: ${embedded.length} pages embedded in the server, ${references.length} skill references`,
  );
}

function tarball(files) {
  const blocks = [];
  const octal = (value, length) => value.toString(8).padStart(length - 1, "0") + "\0";
  for (const [name, content] of files) {
    if (Buffer.byteLength(name) > 100)
      throw new Error(`docs assets: ${name} is too long for a tar header`);
    const header = Buffer.alloc(512);
    header.write(name, 0);
    header.write(octal(0o644, 8), 100);
    header.write(octal(0, 8), 108);
    header.write(octal(0, 8), 116);
    header.write(octal(content.length, 12), 124);
    header.write(octal(0, 12), 136);
    header.write("        ", 148);
    header.write("0", 156);
    header.write("ustar\0" + "00", 257);
    const sum = header.reduce((total, byte) => total + byte, 0);
    header.write(sum.toString(8).padStart(6, "0") + "\0 ", 148);
    blocks.push(header, content, Buffer.alloc((512 - (content.length % 512)) % 512));
  }
  blocks.push(Buffer.alloc(1024));
  return gzipSync(Buffer.concat(blocks), { level: 9 });
}

function skillFiles() {
  const files = fs
    .readdirSync(SKILL_DIR, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => path.relative(SKILL_DIR, path.join(entry.parentPath, entry.name)))
    .sort()
    .map((name) => [name, fs.readFileSync(path.join(SKILL_DIR, name))]);
  const entry = files.find(([name]) => name === "SKILL.md");
  if (!entry) throw new Error(`docs assets: ${SKILL_DIR}/SKILL.md is missing`);
  const frontmatter = entry[1].toString().match(/^---\n([\s\S]*?)\n---\n/)?.[1];
  const name = frontmatter?.match(/^name:\s*(.+)$/m)?.[1].trim();
  const description = frontmatter?.match(/^description:\s*(.+)$/m)?.[1].trim();
  if (name !== "emailauthn" || !description || description.length > 1024) {
    throw new Error(
      "docs assets: SKILL.md needs frontmatter with name: emailauthn and a description of at most 1024 characters",
    );
  }
  return { files, name, description };
}

function writeSkill(client) {
  const { files, name, description } = skillFiles();
  for (const [file, content] of files) write(path.join(client, "skills/emailauthn", file), content);
  write(
    path.join(client, "skills/emailauthn/index.json"),
    JSON.stringify({ files: files.map(([file]) => file) }, null, 2) + "\n",
  );
  const archive = tarball(files);
  write(path.join(client, "emailauthn-skill.tar.gz"), archive);
  write(
    path.join(client, ".well-known/agent-skills/index.json"),
    JSON.stringify(
      {
        $schema: "https://schemas.agentskills.io/discovery/0.2.0/schema.json",
        skills: [
          {
            name,
            type: "archive",
            description,
            url: "/emailauthn-skill.tar.gz",
            digest: `sha256:${createHash("sha256").update(archive).digest("hex")}`,
          },
        ],
      },
      null,
      2,
    ) + "\n",
  );
}

export function writeDocsAssets(client, host = "https://<this host>") {
  const { pages, markdown, groups } = render("");
  for (const page of pages)
    write(path.join(client, twinPath(page.route)), markdown.get(page.route));

  const full = ["# EmailAuthn documentation", "", `> ${DOCS_DESCRIPTION}`];
  for (const page of pages) {
    full.push("", "---", "", `Source: ${page.route}`, "", markdown.get(page.route).trim());
  }
  write(path.join(client, "llms-full.txt"), full.join("\n") + "\n");

  writeSkill(client);
  for (const file of snippetFiles()) {
    if (file.publish) write(path.join(client, file.publish), fs.readFileSync(file.path));
  }

  const intro = [
    `For sign-in UI in a web app, use the drop-in components, \`@micahparks/emailauthn-web\` (custom elements) or \`@micahparks/emailauthn-react\` (${twinPath("/docs/integrate/components")}): they follow the project's sign-in policy. On a server, use the official SDK where your language has one: ${listOf(SDKS, "or")} (${twinPath("/docs/sdks")}). Underneath, and for any other language, the product API is Connect RPC over HTTP: \`POST {base}/emailauthn.v1.{Service}/{Method}\` with a JSON body and \`Authorization: Bearer <API key>\`. \`{base}\` is the instance's public URL plus \`/api\`. Secret keys (\`ea_sk_…\`) stay on a server; publishable keys (\`ea_pk_…\`) may ship in a browser or app. A project with no email provider captures its email instead of sending it.`,
    "",
    `Every docs page below is Markdown. Coding agents can install the EmailAuthn skill instead of reading pages one by one: \`npx skills add ${host}\`, or see [Build with AI](${twinPath("/docs/build-with-ai")}).`,
  ];
  const index = [];
  for (const group of groups) {
    index.push("", `## ${group.title}`, "");
    for (const page of group.pages) {
      index.push(`- [${page.nav ?? page.title}](${twinPath(page.route)}): ${page.description}`);
    }
    if (group.pages.some((page) => page.route === "/docs/reference")) {
      index.push(
        `- [OpenAPI document](/api/openapi.json): the product API as OpenAPI 3.1, for tools that import OpenAPI and for languages with no SDK. Where the language has one (${SDKS.join(", ")}), use the official SDK instead.`,
      );
    }
  }
  const optional = [
    "- [llms-full.txt](/llms-full.txt): every docs page in one file",
    "- [Agent skill](/skills/emailauthn/SKILL.md): the EmailAuthn skill's entry file",
  ];
  return { intro, index, optional };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) generate();
