import { readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";

import { build } from "esbuild";
import { expect, test } from "vitest";

const root = new URL("..", import.meta.url).pathname;
const manifest = JSON.parse(readFileSync(`${root}package.json`, "utf8")) as Record<string, Record<string, string>>;

const external = Object.keys(manifest["peerDependencies"]!).flatMap((name) => [name, `${name}/*`]);

// What the package adds to a page that already has React and `@micahparks/emailauthn-web`, minified and gzipped. The
// budget is raised on purpose, in the change that spends it.
const budget = 2_000;

test(`the package adds at most ${budget} bytes gzipped, and bundles neither React nor the elements`, async () => {
  const result = await build({
    absWorkingDir: root,
    entryPoints: ["src/index.ts"],
    bundle: true,
    minify: true,
    format: "esm",
    target: "es2022",
    external,
    write: false,
  });
  const text = result.outputFiles[0]!.text;
  const gzip = gzipSync(text, { level: 9 }).length;
  console.info(
    `@micahparks/emailauthn-react: ${Buffer.byteLength(text)} bytes minified, ${gzip} gzipped (budget ${budget})`,
  );
  expect(gzip).toBeLessThanOrEqual(budget);
  expect(text).toMatch(/from"@micahparks\/emailauthn-web"/);
  expect(text).toMatch(/from"react"/);
  expect(text.startsWith('"use client";')).toBe(true);
});

test("it names the product only where a developer reads it", async () => {
  const result = await build({
    absWorkingDir: root,
    entryPoints: ["src/index.ts"],
    bundle: true,
    external,
    write: false,
  });
  const technical =
    /@micahparks\/emailauthn-web(\/core)?|\bimport_emailauthn_web\w*|emailauthn-(sign-in|sign-out|user-button|user-profile|error|step|change)|\b(EmailauthnProvider|EmailauthnError|createEmailauthn|useEmailauthn)\b/g;
  const text = result.outputFiles[0]!.text.replaceAll(/^\s*\/\/.*$/gm, "");
  expect(text.replaceAll(technical, "")).not.toMatch(/emailauthn/i);
});

test("it depends on nothing but its peers", () => {
  expect(manifest["dependencies"]).toBeUndefined();
  expect(Object.keys(manifest["peerDependencies"]!).sort()).toEqual(["@micahparks/emailauthn-web", "react"]);
});
