# TinyRSS

TinyRSS is a single-user RSS reader in one Go binary. It stores data in SQLite
and uses little memory when idle.

## Preview

| Desktop | Mobile: article list | Mobile: reading pane |
| --- | --- | --- |
| <img src="docs/home-1.webp" alt="TinyRSS on desktop: folders, unread badges and the reading pane" width="100%"> | <img src="docs/mobile-1.webp" alt="TinyRSS on a phone: article list with filters" width="100%"> | <img src="docs/mobile-2.webp" alt="TinyRSS on a phone: reading pane with previous and next article" width="100%"> |

## Features

- Subscribe by URL, with feed autodiscovery; **Detect** fills in the details
- Folders, unread badges, read/unread, stars, filters, full-text search (FTS5)
- Background polling with conditional GET, so an unchanged feed costs a 304
- Server-side article extraction for the reading pane
- Stats page with per-feed article trends; OPML import and export
- Optional token auth
- Installable as an app: the shell loads offline, articles don't
- One binary with the frontend inside it

## Quick start

You need Go and bun.

```sh
make build
TINYRSS_TOKEN=$(openssl rand -hex 32) ./tinyrss -addr 127.0.0.1:8087 -db data/tinyrss.db
```

Open http://127.0.0.1:8087 and paste the token.

Other targets: `make dev` runs Go on `:8087` and Vite on `:5173` with hot reload
(dev token `tinyrss`, `/api` proxied to Go), `make web` builds the frontend,
`make run` runs it, `make test` runs both test suites, `make clean` removes
build output and runtime data.

## Docker

Save this as `docker-compose.yml` and run `docker compose up -d`:

```yaml
services:
  tinyrss:
    image: ghcr.io/0x-jerry/tinyrss:latest
    restart: unless-stopped
    ports:
      - "8087:8087"
    environment:
      TINYRSS_TOKEN: change-me  # openssl rand -hex 32
    volumes:
      - tinyrss-data:/data

volumes:
  tinyrss-data:
```

Then open http://127.0.0.1:8087 and log in with the token you set. To build the
image from this checkout instead of pulling it, add `--build`. The image is
multi-stage: bun builds the frontend, Go embeds it, Alpine runs it. The database
lives in the `tinyrss-data` volume at `/data`, and the container listens on
`0.0.0.0:8087`, so a token is required.

## Configuration

| Flag | Env | Default | Notes |
| --- | --- | --- | --- |
| `-addr` | | `127.0.0.1:8087` | Listen address |
| `-db` | | `data/tinyrss.db` | Migrations run on first start |
| `-token` | `TINYRSS_TOKEN` | empty | Env wins over the flag |

With a token set, every `/api/*` route except `/api/health` needs
`Authorization: Bearer <token>`, compared in constant time. Without one, auth is
off, so bind to loopback only.

## License

MIT. See [LICENSE](LICENSE).
