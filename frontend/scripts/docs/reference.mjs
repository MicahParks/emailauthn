import { createFileRegistry, fromBinary } from "@bufbuild/protobuf";
import { FileDescriptorSetSchema } from "@bufbuild/protobuf/wkt";
import { spawnSync } from "node:child_process";
import * as fs from "node:fs";
import * as path from "node:path";

import { snippetFiles } from "../../../docs/snippets.mts";
import { DOCS_DIR, pageFile, readPages } from "../../../docs/vite.mts";
import { checkExamples } from "./examples.mjs";
import { renderPages } from "./generated-pages.mjs";
import { buildModel } from "./model.mjs";
import { openapi } from "./openapi.mjs";
import { REPO } from "./pages.mjs";
import { readmeCodeProblems } from "./readme-code.mjs";
import { fail } from "./reference-common.mjs";

function loadRegistry() {
  const result = spawnSync("buf", ["build", "--path", "proto/emailauthn/v1", "-o", "-"], {
    cwd: REPO,
    maxBuffer: 64 << 20,
  });
  if (result.status !== 0) {
    fail(`buf build failed\n${result.stderr}`);
  }
  return createFileRegistry(fromBinary(FileDescriptorSetSchema, result.stdout));
}

const registry = loadRegistry();
checkExamples(registry);
const model = buildModel(registry);
fs.writeFileSync(path.join(DOCS_DIR, "api.json"), JSON.stringify(model, null, 2) + "\n");
const openapiJson = JSON.stringify(openapi(registry, model), null, 2) + "\n";
for (const file of [
  path.join(DOCS_DIR, "openapi.json"),
  path.join(REPO, "internal/openapi/openapi.json"),
]) {
  fs.writeFileSync(file, openapiJson);
}

const { files, descriptions } = renderPages(model);
for (const [slug, content] of Object.entries(files)) {
  fs.writeFileSync(path.join(DOCS_DIR, pageFile(slug)), content);
}
const groups = readPages();
for (const page of groups.flatMap((group) => group.pages)) {
  if (descriptions.has(page.slug)) page.description = descriptions.get(page.slug);
}
fs.writeFileSync(path.join(DOCS_DIR, "pages.json"), JSON.stringify(groups, null, 2) + "\n");

const stale = readmeCodeProblems(REPO);
if (stale.length > 0) {
  fail(stale.join("\n"));
}

for (const file of snippetFiles()) {
  if (file.source) fs.copyFileSync(path.join(REPO, file.source), file.path);
}

console.log(
  `docs reference: ${model.services.reduce((n, s) => n + s.methods.length, 0)} methods, ${model.messages.length} messages, ${model.enums.length} enums, ${model.errors.length} reasons`,
);
