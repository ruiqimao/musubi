# Musubi Protocol (`musubi.v1`)

`proto/musubi/v1/` defines the `musubi.v1` API using Protobuf Edition 2023 and [Connect](https://connectrpc.com/). See [`minimal-server/`](../minimal-server/) for a reference implementation.

## Transport

- RPCs are served over HTTP using the **Connect protocol** with binary Protobuf payloads (`application/proto` for unary RPCs and `application/connect+proto` for `SyncService.Watch`) at standard Connect paths (`/musubi.v1.<Service>/<Method>`) under the server's base URL.
- All `musubi.v1` RPCs and image routes require `Authorization: Bearer <access_token>`. Missing, expired, or invalid tokens must return HTTP `401 Unauthorized` (with `WWW-Authenticate: Bearer error="invalid_token"`), which clients use to trigger token refresh.

## Services

| Service | Purpose |
| --- | --- |
| `SyncService` | State-based library sync (`Sync`) and change notifications (`Watch`). |
| `CatalogService` | Browsing, searching, and filtering catalogs. |
| `SeriesService` | Live series/chapter lookup, page lists, chapter downloads, and reading state updates. |
| `LibraryService` | Library membership, category management, and library refresh triggers. |
| `HistoryService` | Reading history listing and deletion. |
| `MetadataService` | Server implementation name and version. |

## Authentication

Tokens are issued via standard OAuth 2.0 Authorization Code + PKCE (`S256`) supporting `authorization_code` and `refresh_token` grants:

- **Discovery (RFC 8414):** Serve unauthenticated OAuth 2.0 Authorization Server Metadata at `GET /.well-known/oauth-authorization-server`. Clients validate that:
  - `issuer` matches the server's base URL exactly (no trailing slash).
  - `response_types_supported` includes `"code"` and `code_challenge_methods_supported` includes `"S256"`.
  - `authorization_endpoint` and `token_endpoint` use `https` (or match the server's own scheme for local `http`).
- **Client identity:** Public client (`token_endpoint_auth_methods_supported: ["none"]`) using `client_id=musubi` with exact-match `redirect_uri` allowlisting (`musubi://auth/callback` for the Musubi app).
- **Token response:** In addition to standard OAuth fields (`access_token`, `token_type`, `expires_in`, `refresh_token`), `token_endpoint` must return a stable, opaque `user_id` string identifying the authenticated account. Clients preserve local state when signing back into the same `user_id` and wipe it when switching to a different `user_id`.

## Incremental Sync

`SyncService` keeps a client's local copy of **library state** up to date: every `Catalog` and `Category`, the `LibraryRefresh` singleton, and every `Series` in the user's library along with its `LibraryEntry`, `Chapter`s, and `ChapterState`s. Everything outside the library (browsing, non-library series, page lists, and history) is queried live via the other services.

1. **Initial sync:** The client calls `Sync` with `since_state` unset. The server returns all resources currently in synced scope across one or more pages (with tombstones omitted) and a `new_state` token on each page. The client repeats `Sync(since_state = new_state)` until `has_more` is false.
2. **Incremental updates:** On subsequent syncs, the client passes its last `new_state`. The server returns only resources created, updated, or removed since that state:
   - Each page is self-contained: upserts arrive in dependency order (`catalogs`, `categories`, `series`, `library_entries`, `chapters`, `chapter_states`, `library_refresh`) before removals, and any referenced `Category`, `Series`, or `Chapter` must already exist on the client or ride along on that page.
   - When a series enters the library after `since_state`, the server returns the series in full (including its chapters and non-default chapter states).
   - Removals cascade: removing a series (`removed_series_ids`, including when it leaves the library) implicitly removes its `LibraryEntry`, `Chapter`s, and `ChapterState`s; removing a chapter (`removed_chapter_ids`) implicitly removes its `ChapterState`.
   - Unchanged chapters at the default state (unread, unbookmarked, page 0) may be omitted, but resetting a chapter back to the default state emits a `ChapterState` rather than a removal.
3. **Resync:** If the server can no longer compute a delta from `since_state` (for example, after a restart or tombstone compaction), it returns `resync`. The client runs a full sync from empty state and, once `has_more` is false, prunes any local synced resource that was not returned.
4. **Live notifications (`Watch`):** `SyncService.Watch` emits the server's current state token immediately on open, again whenever synced state changes, and periodically as a keepalive. Because clients compare the watched token against their local `new_state` to decide whether to call `Sync`, `Watch` must emit the same state token that `Sync` converges to when caught up.

## Images

`ImageRef.path` is an opaque path relative to the server's base URL (for example, `/images/<id>`).

- Fetch via `GET <base_url><ImageRef.path>` with `Authorization: Bearer <access_token>`.
- Paths act as immutable cache keys: change `ImageRef.path` when and only when the underlying image changes.
- Image responses should return an `image/*` `Content-Type` and `X-Content-Type-Options: nosniff`.

## Chapter Download Archives

`SeriesService.CreateChapterDownloads` returns temporary, **unauthenticated** relative `download_path` URLs so clients can hand downloads off to background OS transfer managers without refreshing bearer tokens.

- Serve `GET` and `HEAD <base_url><download_path>` without requiring an `Authorization` header (return `404` for unknown or expired tokens).
- Responses must use `Content-Type: application/zip` and support `Content-Length` and HTTP `Range` requests.
- Each ZIP archive must contain:
  - `pages.pb` — binary-serialized `musubi.v1.ListPagesResponse` for the chapter.
  - `pages/<index>` — raw image bytes for each page, 0-indexed (`pages/0`, `pages/1`, …) matching the order of `pages` in `pages.pb`.

## Validation

From the repository root:

```sh
buf lint
buf build
```
