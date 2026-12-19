import { fromJson } from "@bufbuild/protobuf";
import * as fs from "node:fs";
import * as path from "node:path";

import { readSnippet, SNIPPETS_DIR } from "../../../docs/snippets.mts";
import { DOCS_DIR, pageFile, readPages } from "../../../docs/vite.mts";
import { fail, pages, PKG } from "./reference-common.mjs";

function curlCode(snippet) {
  return snippet.tabs.find((tab) => tab.file === "curl.sh")?.code ?? "";
}

function curlBody(curl) {
  return curl.match(/-d '([\s\S]*?)'(?:\n|$)/)?.[1];
}

export function snippetExample(name) {
  const snippet = readSnippet(name);
  const body = curlBody(curlCode(snippet));
  return {
    request: body && JSON.parse(body),
    response: snippet.response && JSON.parse(snippet.response),
  };
}

export function checkExamples(registry) {
  const problems = [];
  const parse = (typeName, json, where) => {
    const desc = registry.getMessage(`${PKG}.${typeName}`);
    if (!desc) {
      problems.push(`${where}: ${typeName} is not a message of ${PKG}`);
      return;
    }
    try {
      fromJson(desc, JSON.parse(json), { registry });
    } catch (error) {
      problems.push(`${where}: not a valid ${typeName}: ${error.message}`);
    }
  };
  for (const name of fs.readdirSync(SNIPPETS_DIR).sort()) {
    const snippet = readSnippet(name);
    const { meta, response } = snippet;
    if (meta.message && response) {
      parse(meta.message, response, `${name}/response.json`);
    }
    if (!meta.rpc) {
      continue;
    }
    const [service, method] = meta.rpc.split(".");
    const rpc = registry.getService(`${PKG}.${service}`)?.methods.find((m) => m.name === method);
    if (!rpc) {
      problems.push(`${name}/meta.json: ${meta.rpc} is not a method of ${PKG}`);
      continue;
    }
    const curl = curlCode(snippet);
    if (!curl.includes(`/api/${PKG}.${service}/${method} `)) {
      problems.push(`${name}/curl.sh does not call /${PKG}.${service}/${method}`);
    }
    const body = curlBody(curl);
    if (!body) {
      problems.push(`${name}/curl.sh has no -d '…' JSON body`);
    } else {
      parse(rpc.input.name, body, `${name}/curl.sh`);
    }
    if (response) {
      parse(rpc.output.name, response, `${name}/response.json`);
    }
  }
  const generated = new Set(Object.values(pages).map((page) => page.slug));
  for (const file of readPages().flatMap((group) =>
    group.pages.filter((page) => !generated.has(page.slug)).map((page) => pageFile(page.slug)),
  )) {
    const source = fs.readFileSync(path.join(DOCS_DIR, file), "utf8");
    for (const [, message, json] of source.matchAll(
      /```json title="(\w+) request"\n([\s\S]*?)```/g,
    )) {
      parse(`${message}Request`, json, `${file} (${message} request)`);
    }
  }
  if (problems.length > 0) {
    fail(`examples disagree with the proto\n${problems.join("\n")}`);
  }
}
