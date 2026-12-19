# Notes

A page and a one-endpoint API. Nobody can sign in yet, so `GET /api/me` answers 401 to everyone.

- `./build.sh` builds the app with the Dart SDK in Docker.
- `./start.sh` serves it on `PORT`, 8080 by default.
- `public/` holds the page.

## TODO

Email sign-in.
