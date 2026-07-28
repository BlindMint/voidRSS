# VoidRSS implementation plan

This document is both the product plan and the implementation ledger. A checked
item is present in the codebase; it is not a promise that the alpha behavior is
already production-hardened.

## Product contract

VoidRSS is a single-user, self-hosted reader for hundreds or thousands of feeds
and hundreds of thousands of retained articles. Its default experience is quiet:
chronological content, a small number of visible controls, strong keyboard
navigation, and no recommendation algorithm deciding what the user may see.

The app runs as one Docker container with one `/data` volume. The production
binary serves both the Go API and the compiled Svelte application. Authelia is
the identity provider at the reverse-proxy boundary; VoidRSS additionally
requires an exact trusted-user header match.

## Architecture

```text
Browser / installed PWA
        |
        v
Svelte 5 static client
        |
        v
Go HTTP API and scheduler
        |
        +---- safe HTTP fetcher ---- RSS / Atom / JSON Feed websites
        |
        +---- SQLite WAL + FTS5 ---- /data/voidrss.db
        |
        +---- uploaded appearance assets and backups under /data
```

The scheduler and HTTP server share a process but have deliberately separate
packages. SQLite is the source of truth. This keeps deployment and backup simple
without introducing Redis, a message broker, or a second database for a
single-user workload.

## Milestone 1: runnable vertical slice

- [x] Svelte 5, TypeScript, and Vite frontend.
- [x] Minimal three-pane desktop layout and one-pane mobile navigation.
- [x] Light, dark, and system themes.
- [x] Compact/comfortable density and UI/reader font presets.
- [x] Custom JPEG, PNG, GIF, or WebP background upload.
- [x] Go API embedded with the built frontend.
- [x] Exact Authelia user-header authorization.
- [x] Same-origin checks for browser mutations and restrictive response headers.
- [x] SQLite WAL, foreign keys, busy timeout, migrations, and FTS5.
- [x] RSS, Atom, and JSON Feed parsing.
- [x] Website `<link rel="alternate">` feed discovery.
- [x] Conditional requests using ETag and Last-Modified.
- [x] Global and per-host fetch concurrency.
- [x] Exponential retry delay after failures.
- [x] Network egress checks that reject private, loopback, link-local, multicast,
  credential-bearing, and non-HTTP(S) feed targets.
- [x] Stable article aliases and content-hash updates that preserve local state.
- [x] Server-side HTML sanitization.
- [x] Read, saved, and archived article state.
- [x] Nested folders with many-to-many feed membership.
- [x] Article labels and full-text search.
- [x] Newest/oldest order and feed/folder/status filters.
- [x] Cursor pagination.
- [x] OPML import plus scoped export for all, enabled, disabled, error,
  unfoldered, or recursively selected folder subscriptions.
- [x] Versioned ZIP export/import for subscriptions, Web Feed Builder
  definitions, saved/labelled articles, read/archive state, and optional stored
  content.
- [x] VoidRSS-native static HTML Web Feed Builder using validated CSS selectors,
  safe network fetching, preview, editing, and normal scheduled ingestion.
- [x] Advisory cleanup preview and explicit cleanup execution.
- [x] SQLite-native consistent backups and a database doctor command.
- [x] Multi-stage, non-root, read-only Docker image.
- [x] Traefik Compose labels for the existing `datashard-network`.

### Alpha hardening work

- [ ] Add integration tests with a local malicious redirect/DNS fixture.
- [ ] Add parser fixtures for malformed RSS, Atom, JSON Feed, encodings, and very
  large documents.
- [ ] Replace per-article label lookups with batched queries.
- [ ] Record UI mutations in `change_log` and honor client mutation IDs for
  retry-safe offline writes.
- [ ] Broadcast refresh and mutation changes through server-sent events.
- [ ] Add database benchmarks at 100k, 500k, and 1m articles.
- [ ] Add Playwright keyboard, narrow-screen, and accessibility tests.
- [ ] Make OPML import a durable background job with a review/dry-run screen.
- [x] Add a validated, versioned export/import format for saved, labelled, read,
  and archived state so migration can include more than subscriptions.

Exit criteria: no known data-loss path, repeatable backup/restore exercise,
accessible primary workflows, and acceptable list/search latency at 500k rows.

## Milestone 2: reading and organization

### Library organization

- [x] Consolidate folder management into the Feeds tab as a searchable,
  bookmark-manager-style Collections tree. Selecting a collection shows its
  directly assigned feeds in the adjacent inventory.
- [x] Show an explicit "Unfoldered" collection with per-feed "Add to collection…"
  assignment.
- [x] Allow collection creation, inline rename, ordering, drag-to-nest, and
  explicit "Move to…" reparenting without deletion; preserve cycle protection.
- [x] Keep feed rows compact with an always-visible action menu, and open feed
  settings in a focused modal instead of expanding inventory rows.
- [x] Feed inventory search, filter (enabled/disabled/errors/unfoldered), and
  sort; folder membership as chips plus typeahead add on the feed editor.
- [x] Add folder ordering and explicit bulk move/add/remove operations.
- [x] Add folder membership controls to each feed's edit view. A feed may remain
  in more than one folder; the UI must not accidentally collapse this to a
  single-folder model.
- [x] Use the same `feed_folders` relationships for manually added and
  OPML-imported feeds. Add tests proving that either origin can subsequently be
  organized in exactly the same way.
- [x] Merge imported folder memberships when an OPML feed already exists instead
  of silently losing that organization.
- [ ] Move that automatic merge into the planned OPML review/dry-run screen.
- [x] Apply nested folder scope recursively and consistently to unread counts,
  article views, refresh, mark-read, and export.
- [x] Preserve and reparent child folders when deleting a parent folder.

### Sidebar and responsive shell

- [x] Nested subscription tree: feeds under folders (multi-folder membership
  supported), Unfoldered group, collapsible folders with persisted expand state,
  and a sticky filter for folders/feeds/labels.
- [x] Expose a clear desktop sidebar toggle in the top bar and retain a keyboard
  shortcut for it.
- [x] Add a drag handle for resizing the primary sidebar within sensible minimum
  and maximum widths. Persist the chosen width and collapsed state in appearance
  settings, and provide a reset-to-default action.
- [x] Keep resize targets keyboard accessible and avoid shrinking the article
  list or reader below their usable minimum widths.
- [x] Fix responsive back controls so mobile navigation buttons render only in
  the responsive mobile layout and always perform a pane transition.
- [ ] Add Playwright regression coverage for desktop-width, narrow
  desktop-window, and phone layouts.

### Refresh controls and progress

- [x] Add force-refresh actions for the current feed, current folder, and all
  enabled feeds.
- [x] Represent each batch refresh as a durable operation with total, completed,
  succeeded, and failed counts. Reuse active work rather than enqueueing
  duplicate fetches for the same feed.
- [x] Show quiet progress: a thin top-edge bar or compact `current/total`
  indicator that disappears after completion. Keep detailed failures behind an
  optional disclosure rather than turning the reader into a monitoring console.
- [x] Poll compact refresh progress and update article counts and the active list
  at completion without disrupting the article currently being read.
- [ ] Replace polling with server-sent events while retaining polling as a
  fallback.

### View controls

- [x] Wire the existing "View options" button to an accessible popover.
- [x] Put layout (split/list/reader), density, thumbnails, feed icons, sort, and
  read-state controls there. Keep the always-visible filter row small and avoid
  duplicating controls without a clear reason.
- [ ] Decide which options are global and which may be remembered per saved view.
  Initial scope and folder views should inherit global defaults.

### Labels, source tags, and filtering

VoidRSS currently supports user-created labels, but it does not ingest
publisher-provided RSS/Atom/JSON Feed categories. Keep their provenance distinct
internally: labels express the user's organization and source tags are untrusted
publisher metadata. They may share the same compact chip treatment in the
reader.

- [x] Persist normalized source tags during ingestion without automatically
  turning them into protected user labels. Bound tag length and count, and avoid
  duplicate tags that differ only by case.
- [x] Return label and source-tag metadata with articles using batched queries.
- [x] Display chips directly below the reader toolbar and above the feed name.
  Show source tags and user labels with a subtle visual distinction.
- [x] Make every chip interactive. Clicking it opens an All Articles result
  filtered to that label or tag, with an obvious removable filter chip.
- [x] Add label and source-tag filter pickers to All Articles, folder, feed,
  saved, and search views.
- [x] Support multiple source-tag filters with explicit match modes
  (`any` / `all` / `none`), scoped tag facets with counts for the current
  view, and an in-column filter panel (replacing the global tag dropdown).
- [x] Show compact label/tag indicators on article-list rows, while
  preventing large publisher tag sets from overwhelming the minimal layout.
- [ ] Keep the existing article-label editor for adding and removing user labels,
  and make its current state discoverable without requiring the user to know
  that the `#` icon is a menu.

### Feed icons

- [x] Use feed-provided image metadata where available and add safe website icon
  discovery as a fallback.
- [x] Fetch icons through the same SSRF-safe client, validate type and size, and
  cache sanitized icon files locally so reading does not leak activity to icon
  hosts.
- [x] Use a quiet generated monogram/color fallback when no usable icon exists.
- [x] Add a `Show feed icons` appearance setting. Apply it consistently to feed
  rows, feeds expanded beneath folders, article-list rows, and the reader header.
  Hiding icons must restore the current text-first spacing rather than leaving
  empty gaps.

### Original article access

- [x] Make the reader title an optional link to the canonical article URL and add
  a clearly labelled top-of-reader "Original" action. Keep the existing compact
  toolbar shortcut and bottom-of-article link.
- [x] Open external articles in a new tab with safe `noopener` behavior, and do
  not make title text harder to select or copy.

### Full-content extraction

- [x] Add explicit on-demand `POST /api/v1/articles/{id}/extract`.
- [x] Fetch only the article's public HTTP(S) URL through the same SSRF-safe client.
- [x] Use the maintained Readeck readability implementation and sanitize its
  output again.
- [x] Keep feed-provided and extracted HTML separately so extraction is reversible.
- [x] Apply strict response-size, redirect, and execution time limits.
- [x] Never execute page JavaScript in the server.
- [ ] Queue "always extract" per-feed work after ingestion.
- [ ] Respect per-feed include/exclude selectors as an escape hatch.
- [x] Add a default `smart on open` mode:
  - render usable feed content immediately;
  - enqueue extraction only when the feed body appears missing or materially
    truncated;
  - never block opening the reader while extraction runs;
  - update the open article in place when extraction completes.
- [x] Offer per-feed `inherit`, `manual`, `smart on open`, `always when opened`,
  and `never` policies, plus a global default.
- [x] Treat `extracted_html` as a persistent cache tied to the article content
  hash. Do not re-fetch a successful extraction on every open; retry failures
  only after a cooldown or explicit user request.
- [ ] Add an optional extracted-content retention policy for old read articles.
  Never evict extracted content from unread, saved, or user-labelled articles,
  and always retain the original feed content.

### Reading typography

- [x] Bundle Spectral normal and italic WOFF2 files locally, add it to
  the reading-font selector, and make Spectral the default serif reader font.
- [x] Retain Source Serif as an alternate. Migrate the existing generic `serif`
  preference without overwriting a reader font the user explicitly selected.
- [x] Verify Spectral at supported text sizes in light and dark themes,
  including bold, italic, code-adjacent text, and long-form article headings.

### Data portability and web feeds

- [x] Rename the library transfer surface to Import & Export.
- [x] Export recursive folder scopes without requiring individual feed
  checkboxes.
- [x] Distinguish interoperable OPML from the VoidRSS archive that preserves
  application-specific state.
- [x] Preserve Web Feed Builder definitions in VoidRSS archives; OPML remains
  standards-oriented and therefore cannot carry those selectors.
- [x] Build feeds from static server-rendered HTML with a repeating-item CSS
  selector and field selectors for title, link, content, summary, date, author,
  and thumbnail.
- [x] Validate and preview selectors before creation, retain editing and test
  controls in feed management, and process web feeds through the normal refresh
  and retention pipeline.
- [ ] Add optional transform helpers for awkward markup only after real-world
  selector usage identifies a small, safe set. Do not add arbitrary script
  execution.

### Saved views and query language

Define a small query grammar that maps to parameterized SQL:

```text
status:unread folder:"Technology" label:longread
feed:"Example" after:30d has:enclosure
title:"release notes" -label:ignore
```

Saved views store the query, order, and preferred layout. Parsing must produce an
AST; user input must never be concatenated into SQL.

### Rules

Rules run after ingestion and when manually replayed:

- predicates: feed, folder, title, author, URL, content terms, age, enclosure;
- actions: add/remove label, save, mark read, archive, request extraction;
- deterministic order and a visible execution log;
- dry-run preview before enabling a rule;
- no scripting language in the first implementation.

### Media and usability

- Render enclosures with native audio/video controls.
- Add optional image-proxy privacy mode and remote-image blocking.
- Add a distraction-free reader route suitable for sharing to another device.
- Add mark-read-on-scroll as an opt-in alternative to open/manual behavior.
- Add command palette and configurable key bindings after the core shortcuts
  have stabilized.

## Milestone 3: synchronization and compatibility

### Google Reader-compatible API

Implement compatibility as a separate adapter over the same store:

- token-based app credentials independent of the Authelia browser session;
- `/reader/api/0/subscription/list`;
- `/reader/api/0/tag/list`;
- `/reader/api/0/unread-count`;
- `/reader/api/0/stream/items/ids`;
- `/reader/api/0/stream/contents/*`;
- `/reader/api/0/edit-tag`;
- `/reader/api/0/mark-all-as-read`.

Test against maintained clients such as NetNewsWire and Read You. Store only a
password hash or encrypted token material, provide revocation, rate-limit failed
authentication, and do not accept a forgeable proxy header on an exposed port.

### WebSub

- Discover hubs and topics from parsed feeds.
- Generate an unguessable callback token per subscription.
- Expose only the callback route outside Authelia.
- Verify subscription challenges and content signatures.
- Treat notifications as a hint to enqueue a normal conditional fetch; never
  trust notification content as the article source.
- Renew leases and fall back to periodic polling.

### Offline mutations

- Cache a configurable recent window rather than the complete archive.
- Queue read/save/label changes in IndexedDB with UUID mutation IDs.
- Apply batches transactionally through an idempotent mutation endpoint.
- Resolve conflicts with monotonic timestamps and explicit user state winning
  over feed refreshes.

## Milestone 4: scale and operations

### Scheduling

Move in-memory claims fully onto the existing `jobs` table:

- leases with crash recovery;
- priority for manually requested refreshes;
- feed-specific minimum/maximum intervals;
- adaptive polling based on observed publication cadence;
- `Retry-After` support;
- random jitter to avoid synchronized traffic;
- host-level circuit breaking and visible health history.

Hundreds of feeds work with a modest worker pool; additional workers should be
added only after measuring bandwidth, database write contention, and publisher
limits.

### Retention

Cleanup remains disabled by default. The settings screen should always preview:

- candidate count and estimated reclaimed bytes;
- oldest affected article;
- impact grouped by feed;
- protected unread/saved/labelled counts;
- the exact policy responsible for each candidate.

Add an undo window by first moving candidates into a purge queue. Delete article
content in bounded batches, checkpoint WAL after large runs, and use incremental
vacuum. Never silently delete saved, unread, or labelled content.

### Observability and recovery

- Structured logs with stable event names and redacted URLs where appropriate.
- `/healthz` for liveness and a separate readiness check for migrations/storage.
- Feed health screen showing status, latency, response size, and recent errors.
- Prometheus metrics as an optional endpoint.
- Scheduled rotating backups with retention.
- Documented restore command that validates integrity before replacement.
- Schema migration rollback policy and pre-migration backup for risky changes.

## Data model principles

- There is intentionally no users table in version 1.
- Article-local state lives beside the article because there is one user.
- A feed may belong to more than one folder.
- Labels belong to articles and folders organize subscriptions.
- Remote identity is fallible: GUID, URL, and derived aliases are retained.
- Feed content and extracted content are separate.
- Millisecond Unix timestamps make browser exchange direct and sortable.
- FTS is content-external so articles remain the canonical record.

## Performance targets

Targets should be verified on the home server, not assumed from a workstation:

- bootstrap under 250 ms with 1,000 feeds;
- first article page under 150 ms at 500,000 articles;
- indexed feed/folder/status pages under 100 ms;
- typical FTS query under 500 ms;
- ingestion sustained above 50 articles/second without UI timeouts;
- resident memory below 256 MiB during normal operation;
- bounded feed documents and article pages so a publisher cannot exhaust memory.

SQLite remains the preferred database until measured write contention or
operational needs justify PostgreSQL. The schema and store package are kept
behind interfaces that make a future migration possible, but speculative
database abstraction should not complicate the single-user build.

## Security checklist

- Only Traefik reaches the application in production; there is no host-published
  application port.
- Traefik/Authelia must overwrite, not merely preserve, the trusted
  `Remote-User` identity header.
- The configured user must exactly match `VOIDRSS_AUTH_ALLOWED_USER`.
- `/data`, `.env`, database files, uploads, and backups never enter source
  control.
- Feed and extraction requests use the safe dialer for every redirect.
- HTML is sanitized before storage and a CSP limits rendering.
- Imports and uploads have byte limits.
- Secrets are not included in OPML, exports, logs, or database backups.
- Dependency and container vulnerability scans are release gates.

## AI note

No AI behavior belongs in the initial app. A future optional module could provide
local or user-configured summarization, semantic search, translation, or
classification. If added, it must be disabled by default, disclose where content
is sent, support local providers, avoid training on private reading data without
explicit consent, and never replace chronological feeds or deterministic rules.
