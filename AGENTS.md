# AGENTS.md - VoidRSS

VoidRSS is a single-user RSS reader built with Go, SQLite, and Svelte.

## Commands

```bash
make check
make test
make build
docker compose build
docker compose up -d
```

## Repository rules

- Keep the production application single-container and single-user.
- Serve the statically built Svelte application from the Go binary.
- Persist all mutable application data beneath `/data`.
- Do not add a second Cloudflare Tunnel connector. The host systemd service is active.
- Public routing is Cloudflare Tunnel -> host port 80 -> Traefik -> VoidRSS.
- Keep the normal UI and REST API behind the `authelia@file` middleware.
- Only Google Reader compatibility and WebSub callback routes may bypass Authelia.
- Never commit `.env`, databases, backups, uploaded backgrounds, API passwords, or feed secrets.
- Use explicit SQL and forward-only migrations.
- Sanitize all feed/article HTML and apply SSRF protections to all remote fetches.
- Preserve unread, starred, and labelled articles during cleanup unless the user explicitly overrides protection.

## Style

- Go: `gofmt`, small packages, wrapped errors, `slog`, and context-aware I/O.
- Svelte/TypeScript: 2 spaces, semicolons, single quotes, strict types, and accessible controls.
- Prefer plain CSS design tokens and headless primitives over pre-styled component systems.

