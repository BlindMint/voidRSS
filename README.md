# VoidRSS

VoidRSS is a minimal, modern, single-user RSS reader built with Go, SQLite, and
Svelte. The Svelte frontend is compiled into the Go binary, so production runs as
one container with one persistent `/data` volume.

## Status

VoidRSS is an early, runnable alpha. The current vertical slice includes RSS,
Atom, and JSON Feed ingestion; website feed discovery; nested folders; labels;
full-text search; conditional and scheduled refresh; article state; OPML
import/export; versioned VoidRSS state archives; CSS-selector web feeds; on-demand
readability extraction; cleanup previews; appearance controls; and a responsive
reading interface.

WebSub, rules, saved views, offline mutations, and Google Reader client
compatibility are specified in the implementation plan and remain later
milestones. See [docs/IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md).

AI features are deliberately out of scope for version 1. Future integrations must
remain optional and must never replace chronological reading or explicit filters.

## Development

Requirements:

- Go 1.26+
- Node.js 22+
- npm 11+
- Docker with Compose

```bash
make install
make dev
```

The frontend runs on `http://localhost:5173` and proxies `/api` to the Go server
on `http://localhost:8080`. Development authentication defaults to disabled only
when explicitly configured.

Run all checks:

```bash
make check
```

Build the production image:

```bash
cp .env.example .env
# Set AUTH_ALLOWED_USER and VOIDRSS_SECRET_KEY.
docker compose build
docker compose up -d
```

The production route is intended to be `https://voidrss.datashard.dev` through
the existing systemd-managed Cloudflare Tunnel and Docker Traefik. Do not start
the legacy Docker cloudflared service.

## Data and backups

The database, uploaded backgrounds, and backups live below `/data`. VoidRSS uses
SQLite WAL mode and creates consistent backups using SQLite's backup facilities.
The Import & Export screen can also create a portable ZIP containing selected
subscriptions, Web Feed Builder definitions, article state, and optionally
stored article content. Keep `VOIDRSS_SECRET_KEY` separately; it is intentionally
excluded from exports and backups.

Useful commands:

```bash
docker compose exec voidrss voidrss doctor
docker compose exec voidrss voidrss backup
```

Before starting the container, make sure `./data` is writable by the configured
numeric `PUID` and `PGID`.

## License

VoidRSS is licensed under the GNU Affero General Public License v3.0.
