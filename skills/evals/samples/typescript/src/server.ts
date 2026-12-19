import { readFile } from "node:fs/promises";
import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import { join } from "node:path";

const port = Number(process.env.PORT ?? 8080);
const publicDir = join(import.meta.dirname, "../public");
const pages: Record<string, [string, string]> = {
  "/": ["index.html", "text/html; charset=utf-8"],
  "/app.js": ["app.js", "text/javascript"],
  "/style.css": ["style.css", "text/css"],
};

function sendJSON(res: ServerResponse, status: number, body: unknown) {
  res.writeHead(status, { "Content-Type": "application/json" });
  res.end(JSON.stringify(body));
}

// TODO: sign-in. Nobody can sign in yet, so everyone is signed out.
function me(_req: IncomingMessage, res: ServerResponse) {
  sendJSON(res, 401, { error: "signed out" });
}

const server = createServer(async (req, res) => {
  const { pathname } = new URL(req.url ?? "/", "http://localhost");
  if (req.method === "GET" && pathname === "/api/me") {
    me(req, res);
    return;
  }
  const page = pages[pathname];
  if (req.method !== "GET" || !page) {
    sendJSON(res, 404, { error: "not found" });
    return;
  }
  res.writeHead(200, { "Content-Type": page[1] });
  res.end(await readFile(join(publicDir, page[0])));
});

server.listen(port, () => console.log(`listening on :${port}`));
