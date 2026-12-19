# Notes

A page and a one-endpoint API. Nobody can sign in yet, so `GET /api/me` answers 401 to everyone.

- `./build.sh` builds the app with Swift in Docker, against a copy of connect-swift patched to build on Linux.
- `./start.sh` serves it on `PORT`, 8080 by default, in Docker.
- `public/` holds the page.

## TODO

Email sign-in.
