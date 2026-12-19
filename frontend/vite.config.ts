import { readdirSync, readFileSync, realpathSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { createProcessor } from "@mdx-js/mdx";
import mdx from "@mdx-js/rollup";
import { reactRouter } from "@react-router/dev/vite";
import tailwindcss from "@tailwindcss/vite";
import { remark } from "remark";
import remarkGfm from "remark-gfm";
import { createCssVariablesTheme, createHighlighter } from "shiki";
import { defineConfig, type Plugin } from "vite";
import { docs } from "../docs/vite.mts";

const BACKEND_URL = process.env.BACKEND_URL ?? "http://localhost:8083";
const remoteImport = /@import\s+(?:url\(\s*)?["']?https?:\/\/[^;]*;/g;

const NODE_MODULES = realpathSync("node_modules");

const LICENSES_DIR = fileURLToPath(new URL("../LICENSES/", import.meta.url));
const UI_SDK = fileURLToPath(new URL("../clients/web/src/", import.meta.url));
const LICENSES_MODULE = "virtual:licenses";

function licenseTexts(): Plugin {
  const resolved = `\0${LICENSES_MODULE}`;
  return {
    name: "license-texts",
    resolveId: (id) => (id === LICENSES_MODULE ? resolved : undefined),
    load(id) {
      if (id !== resolved) return;
      const texts: Record<string, unknown> = {};
      for (const file of readdirSync(LICENSES_DIR).filter((name) => name.endsWith(".md"))) {
        const path = LICENSES_DIR + file;
        this.addWatchFile(path);
        texts[file.replace(/\.md$/, "")] = remark().parse(readFileSync(path, "utf8"));
      }
      const json = JSON.stringify(texts, (key, value) => (key === "position" ? undefined : value));
      return `export default ${json};`;
    },
  };
}

function bundledFonts(): Plugin {
  return {
    name: "bundled-fonts",
    enforce: "pre",
    transform(code, id) {
      if (/\.css(?:\?|$)/.test(id)) return code.replace(remoteImport, "");
    },
  };
}

export default defineConfig({
  cacheDir: ".vite",
  plugins: [
    bundledFonts(),
    licenseTexts(),
    ...(docs({
      mdx,
      createProcessor,
      remarkGfm,
      createHighlighter,
      createCssVariablesTheme,
    }) as Plugin[]),
    tailwindcss(),
    reactRouter(),
  ],
  resolve: {
    alias: [
      { find: "~", replacement: fileURLToPath(new URL("./app", import.meta.url)) },
      { find: /^@micahparks\/emailauthn-web$/, replacement: `${UI_SDK}index.ts` },
      { find: /^@micahparks\/emailauthn-web\/core$/, replacement: `${UI_SDK}core/index.ts` },
    ],
  },
  optimizeDeps: {
    entries: ["app/**/*.tsx", "../docs/ui/**/*.tsx"],
  },
  server: {
    host: true,
    port: 5176,
    strictPort: true,
    fs: { allow: [NODE_MODULES] },
    proxy: Object.fromEntries(
      ["/api", "/mcp", "/.well-known"].map((path) => [
        path,
        { target: BACKEND_URL, changeOrigin: false },
      ]),
    ),
  },
});
