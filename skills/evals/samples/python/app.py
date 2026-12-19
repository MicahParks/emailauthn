import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

PUBLIC = Path(__file__).parent / "public"
PAGES = {
    "/": ("index.html", "text/html; charset=utf-8"),
    "/app.js": ("app.js", "text/javascript"),
    "/style.css": ("style.css", "text/css"),
}


class Handler(BaseHTTPRequestHandler):
    def send_body(self, status: int, content_type: str, body: bytes) -> None:
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def send_json(self, status: int, body: object) -> None:
        self.send_body(status, "application/json", json.dumps(body).encode())

    def do_GET(self) -> None:
        path = self.path.split("?", 1)[0]
        if path == "/api/me":
            self.me()
            return
        page = PAGES.get(path)
        if page is None:
            self.send_json(404, {"error": "not found"})
            return
        self.send_body(200, page[1], (PUBLIC / page[0]).read_bytes())

    # TODO: sign-in. Nobody can sign in yet, so everyone is signed out.
    def me(self) -> None:
        self.send_json(401, {"error": "signed out"})


def main() -> None:
    port = int(os.environ.get("PORT", "8080"))
    server = ThreadingHTTPServer(("", port), Handler)
    print(f"listening on :{port}", flush=True)
    server.serve_forever()


if __name__ == "__main__":
    main()
