# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Go SDK client library for the seventhings customer API (`github.com/SeventhingsCompany/customer-api-go`). Pure Go, zero external dependencies (only stdlib). Requires Go 1.25+.

## Commands

```sh
# Run all unit tests
go test ./...

# Run a single test
go test ./client -run TestObjectCreate

# Run integration tests (requires live seventhings instance)
SEVENTHINGS_BASE_URL=https://example.seventhings.com \
SEVENTHINGS_USERNAME=user@example.com \
SEVENTHINGS_PASSWORD=password \
SEVENTHINGS_CLIENT_ID=client-id \
go test -tags=integration -v ./...
```

## Architecture

Two packages:

- **`client/`** — `Client` struct with all API methods. Wraps `net/http` with Bearer token auth. Constructor variants: `New`, `NewWithToken`, `NewWithCredentials`. Low-level HTTP helpers (`Get`, `Post`, `Patch`, `Put`, `Delete`, `GetRaw`, `PostMultipart`) are public and reusable. Each domain (objects, tasks, files, rentals, locations, rooms, users, field definitions, circularity hub, auth, ping) is in its own file.

- **`models/`** — Request/response types, enums, and `APIError`. `ListOptions` handles pagination, sorting, and deep-object filter encoding for the PHP-style API query format.

### Key Patterns

- **Create endpoints** return a `Location` header; use `UUIDFromLocationHeader(resp)` to extract the new resource UUID. CircularityHub uses `IntFromLocationIDHeader(resp)` for integer IDs instead.
- **All API errors** are returned as `*models.APIError` (check with `errors.As`).
- **Tests** use `httptest.NewServer` with a `newTestClient(t, server)` helper defined in `client/client_test.go`. No mocking frameworks.
- **Integration tests** are gated behind `//go:build integration` tag and require four `SEVENTHINGS_*` environment variables.
- **Objects, locations, rooms** use `map[string]any` for fields (schema is dynamic). Tasks, rentals, field definitions use typed structs from `models/`.

### API v0.21728 additions

- **Cross-SDK contract (names):** `CategoriesList`, `ObjectCommentsList/Create/Delete/Resolve/Reopen`, `ObjectPagedHistory`, `TaskListPaged`, `UserListPaged`, `FilesListPaged`, `RentalCaseCreateWithResult`. The `*Paged` suffix marks the replacement of a deprecated or unpaged method (`ObjectHistory`, `TasksList`, `UsersList`, `FilesList` stay; the first three are `// Deprecated:`).
- Plain `page`/`per_page` endpoints (categories, comments) use `models.PageOptions`; history uses `HistoryListOptions`; filter/sort endpoints reuse `ListOptions` (task list, files) or `UserListOptions`/`PersonListOptions`, all of which encode filters through the shared `encodeFilters` (`filter[f][op]=v`, multi-value ops as `filter[f][op][]=v`). `ListOptions.Encode` emits sort keys sorted.
- `RentalCaseCreate` keeps its signature (returns UUID); `RentalCaseCreateWithResult` also returns `SkippedObjectUUIDs` (never nil; an empty or unreadable 201 body yields an empty list, never an error).
- Create endpoints with a `Location-UUID` header (comments, rental cases) go through `locationUUID`, preferring `Location-UUID`, falling back to `Location`.
- Tags: `[]string`. `CreateTask.Tags`/`CreateRentalCase.Tags` are `omitempty`; `UpdateTask.Tags` and `UpdateRentalCase.Tags` are `omitzero` (nil -> omitted, which keeps the stored tags; `[]string{}` -> `[]`, which clears them). Never send `null`: pre-v0.21728 servers reject a `tags` key on rental-case PUT with 400 "additional properties". `UpdateRentalCase.Notify` is `*bool`, `omitempty`.
- `FieldDefinition.DefaultValue` stays `any` (a string list decodes as `[]any`); use `DefaultValueStrings()`.

### Live-server quirks (sdk-conformance-test instance, observed 2026-12-19)

- **The conformance instance did not yet run v0.21728 for most new features.** `GET /categories`, `/object/{uuid}/comments`, `/object/{uuid}/paged-history`, `/task-management/task-list` and `/user-list` answered 404 `NOT_FOUND`; `tags` on task/rental create and `notify` on rental create were rejected with 400 ("additional properties ... not allowed"); `tags`, `may_open`, `is_meta_field` were absent from responses. The integration tests for these skip via `skipIfNotDeployed` (404, or 400 "additional properties") and have never run against a live server: their request/response shapes follow the spec only. Re-run `scripts/run-integration.sh` once the instance is upgraded.
- Verified live: `GET /files` honours `page`/`per_page`, returns `{items,page,per_page,total,sort}` (default 50, no cap of 20) and `filter[...]` (`eq`, `like`); `GET /persons` and `/persons/count` honour `filter` and `quick_search` (quick_search overrides filter).
- PHP empty maps serialize as `[]`: list responses carry `"sort": []`. `models.SortMap` (used by `TaskListResponse.Sort`) decodes both `{}` and `[]`.
- Unknown `filter` field on `/persons` answers **500** ("Unknown property"), not the 400 the spec declares. The SDK passes the `APIError` through unchanged.
- `POST /rental-management/rental-case` for an object already reserved in the period answered **400** "Rental case references are not available", not 201 with `skipped_object_uuids`; the 201 body is empty on this instance.
- `/files` returns relative `data_uri`/`thumbnail_uri` paths.
- Task sort directions: the spec enum is lowercase, so `TaskListPaged` lowercases whatever `SortASC`/`SortDESC` the caller used (`ListOptions.EncodeLowercaseSort`). Unverified live.
- `docs/` is gitignored: `docs/openapi.json` and `docs/openapi.yaml` are local reference copies (yaml via `yaml.safe_dump(json, sort_keys=False, allow_unicode=True)`), not committed.
