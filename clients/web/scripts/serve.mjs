import { fileURLToPath } from "node:url";

import { context } from "esbuild";

const root = fileURLToPath(new URL("..", import.meta.url));
const port = Number(process.env.PORT ?? 5196);

const bundle = await context({
  absWorkingDir: root,
  entryPoints: ["playground/main.ts"],
  outdir: "playground/built",
  bundle: true,
  format: "esm",
  target: "es2022",
  sourcemap: "inline",
  write: false,
});
await bundle.serve({ host: "127.0.0.1", port, servedir: "playground" });
console.log(`playground: http://localhost:${port}`);
