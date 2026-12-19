import * as fs from "node:fs";
import * as path from "node:path";

import { oauthErrors, oauthPackages } from "../../../docs/partials/errors.mjs";
import { REPO } from "./pages.mjs";
import { fail } from "./reference-common.mjs";

function goSources(packages) {
  return packages
    .flatMap((p) =>
      fs
        .readdirSync(path.join(REPO, p), { recursive: true })
        .filter((file) => file.endsWith(".go") && !file.endsWith("_test.go"))
        .map((file) => path.join(p, file)),
    )
    .sort()
    .map((file) => [file, fs.readFileSync(path.join(REPO, file), "utf8")]);
}

function snake(code) {
  return code.replace(/([a-z])([A-Z])/g, "$1_$2").toLowerCase();
}

function procedureList(source, name) {
  const block = source.match(new RegExp(`var ${name} = \\[\\]string\\{([^}]*)\\}`));
  if (!block) {
    fail(`internal/rpc/product/auth.go no longer declares ${name}`);
  }
  return block[1];
}

export function callerLists() {
  const source = fs.readFileSync(path.join(REPO, "internal/rpc/product/auth.go"), "utf8");
  const procedures = (name) =>
    [
      ...procedureList(source, name).matchAll(/emailauthnv1connect\.(\w+Service)(\w+)Procedure/g),
    ].map(([, service, method]) => `${service}.${method}`);
  return {
    publishable: procedures("publishableProcedures"),
    user: procedures("userProcedures"),
    userServices: [
      ...procedureList(source, "userServices").matchAll(/emailauthnv1connect\.(\w+Service)Name/g),
    ].map(([, service]) => service),
  };
}

export function builtMethods() {
  const built = new Set();
  for (const [, source] of goSources(["internal/rpc/product"])) {
    for (const [, name, body] of source.matchAll(
      /^func \(\w+ \*\w+\) (\w+)\([^)]*\) \([^)]*\) \{\n([^\n]*)/gm,
    )) {
      if (!body.includes("connect.CodeUnimplemented")) {
        built.add(name);
      }
    }
  }
  return built;
}

export function scanErrors(packages) {
  const pair = /connect\.Code(\w+),\s*emailauthnv1\.ErrorReason_ERROR_REASON_(\w+)/g;
  const helpers = new Map();
  const apierr = fs.readFileSync(path.join(REPO, "internal/apierr/apierr.go"), "utf8");
  for (const [, name, code, reason] of apierr.matchAll(
    /func (\w+)\(format string[^{]*\{\s*return New\(connect\.Code(\w+), emailauthnv1\.ErrorReason_ERROR_REASON_(\w+)/g,
  )) {
    helpers.set(name, { reason, code: snake(code) });
  }
  if (helpers.size === 0) {
    fail("internal/apierr/apierr.go has no helper constructors to read");
  }
  const found = new Map();
  const add = (reason, code, file) => {
    const entry = found.get(reason) ?? { codes: new Set(), files: new Set() };
    if (code) {
      entry.codes.add(code);
    }
    entry.files.add(file);
    found.set(reason, entry);
  };
  for (const [file, source] of goSources(packages)) {
    for (const [, code, reason] of source.matchAll(pair)) {
      add(reason, snake(code), file);
    }
    for (const [, reason] of source.matchAll(
      /:?=\s*emailauthnv1\.ErrorReason_ERROR_REASON_(\w+)\n/g,
    )) {
      add(reason, null, file);
    }
    for (const [, helper] of source.matchAll(/apierr\.(\w+)\(/g)) {
      if (helpers.has(helper)) {
        const { reason, code } = helpers.get(helper);
        add(reason, code, file);
      }
    }
  }
  return found;
}

export function scanOAuth() {
  const found = new Map();
  const codes = new Set();
  for (const [file, source] of goSources(oauthPackages)) {
    for (const [, reason] of source.matchAll(
      /emailauthnv1\.ErrorReason_ERROR_REASON_(OIDC_\w+)/g,
    )) {
      found.set(reason, (found.get(reason) ?? new Set()).add(file));
    }
    for (const code of oauthErrors) {
      if (source.includes(`"${code}"`)) codes.add(code);
    }
  }
  return { found, codes };
}

export function eventTypeText() {
  const file = path.join(REPO, "internal/wire/enum.go");
  const block = fs.readFileSync(file, "utf8").match(/var eventResources = \[\]string\{([^}]*)\}/);
  if (!block) {
    fail(`${file} no longer declares eventResources`);
  }
  const resources = [...block[1].matchAll(/"(\w+)"/g)].map(([, resource]) => resource);
  return (name) => {
    const text = name.replace(/^EVENT_TYPE_/, "").toLowerCase();
    const resource = resources.find((r) => text.startsWith(`${r}_`)) ?? text.split("_")[0];
    return text === resource ? text : `${resource}.${text.slice(resource.length + 1)}`;
  };
}
