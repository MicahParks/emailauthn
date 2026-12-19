import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";

import { build } from "esbuild";
import { describe, expect, test } from "vitest";

const root = new URL("..", import.meta.url).pathname;

async function bundle(source: string): Promise<{ bytes: number; gzip: number; text: string }> {
  const result = await build({
    absWorkingDir: root,
    stdin: { contents: source, resolveDir: root, loader: "ts" },
    bundle: true,
    minify: true,
    format: "esm",
    target: "es2022",
    legalComments: "eof",
    charset: "utf8",
    write: false,
  });
  const text = result.outputFiles[0]!.text;
  return { bytes: Buffer.byteLength(text), gzip: gzipSync(text, { level: 9 }).length, text };
}

const everything = `import "./src/index.ts";`;

// What a customer's page downloads, minified and gzipped, by what it imports. A budget is raised on
// purpose, in the change that spends it; the test prints the sizes.
const budgets: Record<string, { source: string; gzip: number }> = {
  "the elements, with all eight locales": { source: everything, gzip: 64_500 },
  "the headless client alone": {
    source: `import { createEmailauthn } from "./src/core/index.ts"; console.log(createEmailauthn);`,
    gzip: 7_250,
  },
};

describe("the bundles", () => {
  for (const [name, budget] of Object.entries(budgets)) {
    test(`${name}: within ${budget.gzip} bytes gzipped`, async () => {
      const { bytes, gzip } = await bundle(budget.source);
      console.info(`${name}: ${bytes} bytes minified, ${gzip} gzipped (budget ${budget.gzip})`);
      expect(gzip).toBeLessThanOrEqual(budget.gzip);
      expect(gzip, "the budget is far above the bundle: lower it").toBeGreaterThan(budget.gzip * 0.75);
    });
  }

  test("carry no dependency", () => {
    const manifest = JSON.parse(readFileSync(`${root}package.json`, "utf8")) as Record<string, unknown>;
    expect(manifest["dependencies"]).toBeUndefined();
    expect(manifest["peerDependencies"]).toBeUndefined();
  });

  // The end-user surface names no vendor: the product's name stays in what only a developer reads (tag
  // and event names, procedure paths, the error domain, exported identifiers).
  test("name the product only where a developer reads it", async () => {
    const { text } = await bundle(everything);
    const technical = new RegExp(
      [
        "emailauthn-(sign-in|sign-out|user-button|user-profile|error|step|change)",
        "emailauthn\\.v1\\.",
        "emailauthn\\.com",
        "\\b(createEmailauthn|Emailauthn(Error|SignInElement|UserButtonElement|UserProfileElement))\\b",
      ].join("|"),
      "g",
    );
    expect(text.replaceAll(technical, "")).not.toMatch(/emailauthn/i);
    expect(text).not.toMatch(/secured by|powered by|attribution/i);
    expect(text).not.toMatch(/webawesome/i);
    // Font Awesome Free's attribution comment is its license's one condition, and its only mention.
    const credit = /\/\*! Font Awesome Free [^*]*\*\//;
    expect(text).toMatch(credit);
    expect(text.replace(credit, "")).not.toMatch(/font ?awesome/i);
  });
});

describe("a server render", () => {
  // Node as a framework's server has it: no window, no document, no custom element registry.
  const script = `
    const web = await import("./dist/index.js");
    const core = await import("./dist/core/index.js");
    const client = web.createEmailauthn({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_x" });
    console.log(JSON.stringify({
      browser: typeof window + " " + typeof document + " " + typeof customElements,
      elements: typeof web.EmailauthnSignInElement,
      core: typeof core.createEmailauthn,
      status: client.session.getState().status,
    }));
  `;

  test("imports the built package and makes a client, then lets the process end", () => {
    execFileSync("node", ["scripts/build.mjs"], { cwd: root, stdio: "pipe" });
    const output = execFileSync("node", ["--input-type=module", "--eval", script], {
      cwd: root,
      encoding: "utf8",
      timeout: 10_000,
    });
    expect(JSON.parse(output)).toEqual({
      browser: "undefined undefined undefined",
      elements: "function",
      core: "function",
      status: "loading",
    });
  });
});
