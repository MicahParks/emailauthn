import { existsSync, mkdirSync } from "node:fs";
import { createServer } from "node:http";
import { fileURLToPath, pathToFileURL } from "node:url";

import { build } from "esbuild";

// The React playground: /react.html renders the app in the browser, /react.html?ssr hydrates what
// this process rendered first, as a framework's server would.
const root = fileURLToPath(new URL("..", import.meta.url));
const port = Number(process.env.PORT ?? 5196);

if (!existsSync(`${root}node_modules/@micahparks/emailauthn-web/dist/index.js`)) {
  console.error("Build ../web first: (cd ../web && npm run build).");
  process.exit(1);
}

const shared = { absWorkingDir: root, bundle: true, format: "esm", target: "es2022", logLevel: "warning" };

async function browserBundle() {
  const result = await build({ ...shared, entryPoints: ["playground/main.ts"], sourcemap: "inline", write: false });
  return result.outputFiles[0].text;
}

let renders = 0;
async function serverRender() {
  const directory = `${root}node_modules/.cache/playground`;
  mkdirSync(directory, { recursive: true });
  const outfile = `${directory}/server-${process.pid}-${renders++}.mjs`;
  await build({ ...shared, entryPoints: ["playground/server.ts"], platform: "node", packages: "external", outfile });
  const { render } = await import(pathToFileURL(outfile).href);
  return render();
}

const page = (body) => `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>React playground</title>
    <link rel="icon" href="data:," />
    <style>
      :root { color-scheme: light dark; font-family: system-ui, sans-serif; }
      body { margin: 0; }
      header { display: flex; align-items: center; justify-content: space-between; padding: 0.75rem 1rem; }
      main { display: flex; flex-direction: column; gap: 1rem; padding: 1rem; }
    </style>
  </head>
  <body>
    <div id="root">${body}</div>
    <script type="module" src="/built/main.js"></script>
  </body>
</html>
`;

const server = createServer((request, response) => {
  const url = new URL(request.url, `http://localhost:${port}`);
  const send = (status, type, body) => {
    response.writeHead(status, { "Content-Type": type, "Cache-Control": "no-store" });
    response.end(body);
  };
  const answer =
    url.pathname === "/react.html"
      ? (url.searchParams.has("ssr") ? serverRender() : Promise.resolve("")).then((body) => ["text/html", page(body)])
      : url.pathname === "/built/main.js"
        ? browserBundle().then((text) => ["text/javascript", text])
        : null;
  if (!answer) return send(404, "text/plain", "Not found");
  answer.then(
    ([type, body]) => send(200, type, body),
    (error) => send(500, "text/plain", String(error?.stack ?? error)),
  );
});
server.listen(port, "127.0.0.1", () => console.log(`playground: http://localhost:${port}/react.html`));
