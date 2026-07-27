# Deployment

## Prepare

```bash
cp .env.example .env
openssl rand -base64 32
```

Put the generated value in `VOIDRSS_SECRET_KEY`, set
`VOIDRSS_AUTH_ALLOWED_USER` to the exact Authelia username, and create the data
directory with ownership matching `PUID:PGID`.

The Compose file assumes the external `datashard-network` already exists. It
does not publish a host port; Traefik reaches port 8080 over that network.

## Build and start

```bash
docker compose config --quiet
docker compose build
docker compose up -d
docker compose ps
docker compose logs --tail=100 voidrss
```

Do not start the Docker Compose project in `../cloudflared`. The active public
route uses the systemd-managed Cloudflare connector, host port 80, and Traefik.
Adding `voidrss.datashard.dev` to Cloudflare is a separate infrastructure action
and is intentionally not performed by this repository.

The Compose file defines service-specific `voidrss-force-https` and
`voidrss-authelia` middlewares. The first preserves the original public HTTPS
scheme across the Cloudflare-to-Traefik HTTP hop. The second uses Authelia's
modern ForwardAuth endpoint and copies its verified `Remote-User` response
header to VoidRSS.

## Verify

From inside the container:

```bash
docker compose exec voidrss voidrss doctor
docker compose exec voidrss voidrss healthcheck
```

Through Traefik on the host:

```bash
curl -I -H 'Host: voidrss.datashard.dev' http://127.0.0.1/
```

An unauthenticated response should be redirected or rejected by Authelia. After
sign-in, `/api/v1/bootstrap` should return JSON.

## Backup and restore

Create a consistent live backup:

```bash
docker compose exec voidrss voidrss backup
```

Backups are written below `/data/backups`. Copy them to storage outside the
container volume.

For restoration, stop VoidRSS, preserve the current database and its WAL/SHM
files as a set, copy the selected backup to `data/voidrss.db`, correct ownership,
then start the service and run `voidrss doctor`. Do not replace a live SQLite
database with a plain file copy.
