# seventhings CLI

[![CI](https://github.com/SeventhingsCompany/customer-api-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/SeventhingsCompany/customer-api-cli/actions/workflows/ci.yml)

Command-line interface and terminal UI for the seventhings Customer API (`/customer-api/v1`). It is built on the [Go SDK](https://github.com/SeventhingsCompany/customer-api-go) and covers the same endpoints.

It has two modes:

- **Interactive** (a person in a terminal): run `seventhings` without arguments to open a full-screen UI. Commands print tables and ask before destructive actions.
- **Agent** (scripts, CI, AI agents): JSON on stdout, never prompts, JSON errors on stderr, stable exit codes. Selected with `--agent`, `SEVENTHINGS_MODE=agent`, `CI=true`, or automatically when stdin or stdout is not a terminal.

## Installation

```sh
# Linux / macOS: installs to /usr/local/bin if writable, else ~/.local/bin
curl -fsSL https://raw.githubusercontent.com/SeventhingsCompany/customer-api-cli/main/install.sh | sh

# A specific version, or a custom directory
curl -fsSL https://raw.githubusercontent.com/SeventhingsCompany/customer-api-cli/main/install.sh | sh -s -- --version v1.0.0 --bin-dir ~/bin
```

```powershell
# Windows (PowerShell): installs to %LOCALAPPDATA%\Programs\seventhings and adds it to your PATH
irm https://raw.githubusercontent.com/SeventhingsCompany/customer-api-cli/main/install.ps1 | iex
```

The scripts check the download against `checksums.txt`. If [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) is installed, `install.sh` also verifies the signature. Run the script again to update.

Alternatives:
- Archives for Linux, macOS and Windows (amd64, arm64) are attached to each [release](https://github.com/SeventhingsCompany/customer-api-cli/releases). They include man pages and shell completions.
- From source (Go 1.27.2+): `go install github.com/SeventhingsCompany/customer-api-cli/cmd/seventhings@latest`

### Verifying downloads

`checksums.txt` is signed with [Sigstore](https://www.sigstore.dev/) keyless signing from the release workflow:

```sh
cosign verify-blob checksums.txt \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/seventhingsCompany/customer-api-cli/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c checksums.txt
```

## Quick start

```sh
seventhings auth login --url https://acme.seventhings.com --client-id <client-id> --username me@acme.com
seventhings objects list --filter 'inventory_name like Laptop' --sort -updated_at
seventhings objects get --barcode 102021
seventhings                      # open the interactive UI
```

Tokens are kept in the OS keyring, or in a `0600` file where no keyring exists. They are refreshed automatically. Use `--profile` (or `seventhings config use`) to switch between tenants.

For CI and agents, credentials can come from the environment instead:

| Variable | Purpose |
|---|---|
| `SEVENTHINGS_BASE_URL` | Instance URL |
| `SEVENTHINGS_TOKEN` | Access token (not refreshed) |
| `SEVENTHINGS_USERNAME`, `SEVENTHINGS_PASSWORD`, `SEVENTHINGS_CLIENT_ID` | Log in without a stored session |
| `SEVENTHINGS_PROFILE` | Profile name |
| `SEVENTHINGS_MODE` | `agent` or `interactive` |
| `SEVENTHINGS_RATE_LIMIT` | Requests per minute (default 200, `0` disables) |
| `SEVENTHINGS_IMAGES` | Picture rendering in the UI: `auto`, `kitty`, `iterm2`, `sixel`, `blocks`, `off` |

## Commands

| Group | Commands |
|---|---|
| `objects` | list, count, get (UUID or `--barcode`), create, duplicate, update, delete, archive, unarchive, files add/remove, comments list/create/delete/resolve/reopen, history |
| `rooms`, `locations` | list, count, get, create, update, delete, history |
| `persons` | list (`--filter`, `--quick-search`), count, get (UUID or `--id`), create, update, delete, create-user, history |
| `users` | list (`--filter`), get |
| `tasks` | list (paged, `--tag`), get, create, update, set-status, delete, history |
| `rental-cases` | list, get, create, update, delete, history |
| `catalog-items` (alias `catalog`) | list, get, create, duplicate, update, delete |
| `files` | list (paged, `--filter`), get, upload, download, thumbnail |
| `categories` | list (read-only) |
| `fields` | list, mandatory, missing, get, create, update |
| `hub items`, `hub orders` | circularity hub: list, get, update, delete, add-objects, suggestions, orders |
| `reports` | templates, create (PDF) |
| `api <METHOD> <path>` | any endpoint, raw |
| `auth`, `config` | login/logout/status/token/refresh, profiles |
| `describe` | compact command overview; full machine-readable catalog with `--agent` |

Every command has `--help` and a man page (`man seventhings-objects-list`).

`seventhings describe` shows a compact command overview in an interactive
terminal. Use `--agent` or `--output json` for the complete catalog of commands,
flags and exit codes. Agent mode and output filters (`--jq`, `--fields`) retain
the full structured catalog.

Common flags:
- `-o json|ndjson|yaml|table` sets the output format.
- `--jq <expr>` and `--raw` filter the output and print strings unquoted.
- `--fields a,b` keeps only the named top-level fields.
- `--dry-run` prints write requests instead of sending them.
- `--yes` confirms destructive actions without prompting.

Raw `api DELETE` requests also require confirmation (`--yes` in agent mode).
File downloads, thumbnails and reports refuse to replace an existing output
file unless you pass `--overwrite`. Saves use a private temporary file and
commit only after the complete contents have been written; a failed save does
not truncate the original file. New saved files have private permissions (`0600`
on Unix).

Updates to tasks, rental cases, catalog items and field definitions keep every field you don't give, even though the API replaces the whole record (PUT).

### Product catalog

Requires the instance's product catalog feature and appropriate permissions.
Catalog items contain a `uuid` and a `fields` map. Create/update input is the
field map itself; the CLI wraps it for the API. Object field keys use the
`catalog_object_` prefix; catalog metadata such as `id` has no prefix.

```sh
seventhings catalog-items list --filter 'catalog_object_inventory_name like Laptop' --sort -id
seventhings catalog-items list --all                      # streams every page
seventhings catalog-items create --set catalog_object_inventory_name=Laptop
seventhings catalog-items update <uuid> --set catalog_object_manufacturer=Example
seventhings catalog-items delete <uuid> --yes
```

Updates merge your fields into the current field map before sending PUT, so
omitted fields are retained. Use `--set 'field_key:=null'` to clear a field.
Updating or deleting an item does not change objects created from it.

Create an independent inventory object from catalog master data:

```sh
seventhings objects create --from-catalog <catalog-uuid> --set barcode=NEW-123
seventhings objects create --from-catalog <catalog-uuid> --set barcode=NEW-123 --set actual_room:=7 --dry-run
```

This reads the full item and object schema, translates `catalog_object_` keys to
object keys, and copies writable scalar fields. Supply a new barcode and any
other mandatory object fields. `--set` and `--data` override the copied values;
IDs, audit fields, attachments (including images), relationship lists and
calculated fields are not inherited. The catalog item is unchanged. In the UI,
press `b` on a catalog row or its details to review a prefilled object form.
Esc cancels; failed submissions keep the form for correction and manual retry.

### Duplicating objects and catalog items

```sh
seventhings objects duplicate <source-uuid> --set barcode=NEW-123
seventhings objects duplicate <source-uuid> --set barcode=NEW-123 --set inventory_name='Laptop copy' --dry-run
seventhings catalog-items duplicate <source-uuid> --set catalog_object_inventory_name='Laptop copy'
```

Duplication reads the full source and your instance's object-field definitions,
then creates a new record without changing the source. It copies writable scalar
fields defined in the schema, including custom fields and linked room, location,
person and user IDs. IDs, audit/archive state, barcodes, attachments, relationship
lists, calculated fields and fields absent from the schema are not copied.
Objects require a new, nonempty barcode different from the source. Other unique
fields may also need overrides according to your instance's rules.

Use `--set` or `--data` (inline JSON, `@file`, or `-` for stdin) to override copied
values, just as with create. The result contains the new `uuid`; `--dry-run` shows
the create request without writing. In the interactive UI, select an object or
catalog item and press `u` from the list or details to review a prefilled form.
Submit to create the copy, or press Esc to cancel. Failed submissions retain the
form for correction and manual retry.

### Timed rentals, reminders and thumbnails

Rental create/update accepts `--issue-at` and `--due-at` as RFC 3339 timestamps
including a timezone, and `--is-full-day=false` for timed rentals. Issue/due dates
are still required on create; the return timestamp is exclusive.

```sh
seventhings rental-cases create --title 'Workshop loan' --renter plain:Jane \
  --object <object-uuid> --responsible <user-uuid> \
  --issue-date 2026-12-01 --due-date 2026-12-01 --is-full-day=false \
  --issue-at 2026-12-01T09:00:00+01:00 --due-at 2026-12-01T11:00:00+01:00
seventhings rental-cases update <uuid> --is-full-day --due-date 2026-12-02
seventhings rental-cases update <uuid> --status confirmed   # then borrowed, completed
seventhings tasks update <uuid> --set 'reminders:=[]'       # disable reminders
seventhings tasks update <uuid> --set 'reminders:=[{"unit":"days","value":0}]'
seventhings files thumbnail <file-uuid> --width 320 --height 240 --out thumb.png
```

Omitted task reminders use API defaults on create and retain current reminders
on update. An empty array disables reminders; a zero interval reminds on the
deadline. This also applies to tasks created in the interactive UI. Rental updates
preserve the renter, rental kind and timestamps unless changed. Date-only changes
let the API move stored times to the new dates; `--is-full-day` drops stored times.

Custom thumbnails preserve aspect ratio and require both dimensions, each from
1 to 2000 pixels. Omitting both uses the default thumbnail. The API caches sizes
and may reject excess sizes with HTTP 422. Existing overwrite protection applies.

### Comments, categories, tags and paged lists (API v0.21728)

```sh
seventhings categories list --all
seventhings objects comments create <object-uuid> --text "Screen cracked"
seventhings objects comments list <object-uuid>
seventhings objects comments resolve <object-uuid> <comment-uuid>   # reopen undoes it
seventhings objects comments delete <object-uuid> <comment-uuid> --yes
seventhings objects history <object-uuid> --per-page 100            # has_more instead of total
seventhings tasks list --status open --tag "Summer festival" --sort -deadline
seventhings tasks create --title Inspect --deadline 2027-01-31 --assignee <user-uuid> --object <object-uuid> --tag safety
seventhings tasks update <uuid> --tag a --tag b       # replace the tags
seventhings tasks update <uuid> --clear-tags          # remove all tags
seventhings rental-cases create ... --tag loan --notify
seventhings users list --filter 'lastname like Miller' --sort lastname
seventhings persons list --quick-search "Jane Miller"
seventhings persons list --filter 'email like @acme.com'
seventhings files list --filter 'type = application/pdf' --per-page 20
```

- `tasks list`, `users list`, `files list`, `categories list` and `objects comments list`
  are paged: use `--page`/`--per-page`, or `--all` to stream every page. Task lists
  filter on `uuid`, `status`, `deadline`, `author`, `assignees`, `reference_type`, `title`,
  `slug`, `comment`, `created_at` and `tags`; `--tag` keeps tasks that carry all given tags.
  Files filter on `uuid`, `name`, `type`, `size` and `created_at` and cannot be sorted.
  Users filter on `firstname`, `lastname`, `display_name` and `email` and sort by `id`,
  `email`, `firstname` or `lastname`.
- `--quick-search` on `persons list` searches names and e-mail addresses; the server then
  ignores `--filter`, so the CLI rejects both together.
- Task and rental updates without `--tag`/`--clear-tags` keep the stored tags. Tags are
  1 to 64 characters. `rental-cases create/update` accept `--notify` (and `--notify=false`).
- `rental-cases create` lists objects that could not be reserved as `skipped_object_uuids`
  and exits with code 8 (the rental case itself was created). Servers may instead refuse
  an overlapping reservation with HTTP 400 (exit 5).
- `fields list` shows the `CATEGORY` and `MULTI_SELECT` field types and `is_meta_field`; task and
  rental references carry `may_open`. The interactive forms do not edit `CATEGORY`/`MULTI_SELECT` fields.
- `tasks list --assignee` matches with `like` and `--reference-type` is checked but not sent,
  because the live API finds nothing with `eq`/`in` for assignees or with any operator for
  `reference_type = asset`.

### Agent mode

```sh
seventhings describe                                   # discover commands, flags, exit codes
uuid=$(seventhings objects create --set inventory_name=Laptop --set barcode=SN-1 --jq .uuid --raw)
seventhings objects list --all --fields asset_uuid,barcode > objects.ndjson
seventhings objects delete "$uuid" --yes
```

Errors are a single JSON line on stderr:

```json
{"error":{"code":"not_found","exit_code":4,"message":"Object not found (HTTP 404)","status":404,"body":{...}}}
```

| Exit code | Meaning |
|---|---|
| 0 | success |
| 1 | generic or network error |
| 2 | usage: invalid arguments, missing input, or `--yes` required |
| 3 | not logged in, 401 or 403 |
| 4 | not found |
| 5 | 400, 409 or 422 (validation) |
| 6 | rate limited after retries |
| 7 | server error |
| 8 | partial success (HTTP 207, or a rental case created without some unavailable objects) |

### Rate limiting

The API allows 200 requests per minute by default. The CLI enforces this client-side and retries `429` responses, honoring `Retry-After`. For tenants with a different limit, use `--rate-limit`, `SEVENTHINGS_RATE_LIMIT`, or `seventhings config set <profile> --profile-rate-limit N`. The limit applies per process.

The CLI shares one transport limit across API calls and authentication; the SDK's
additional default limiter is disabled so CLI overrides (including `0`) still
work. Valid `Retry-After` delays are honored in full, including those above 60
seconds; missing or invalid values use bounded exponential backoff. Waiting is
cancelable. SDK response headers are retained on API errors without being logged.

## Interactive UI

`seventhings` (or `seventhings ui`) opens a full-screen UI with a tab for each resource:
- **CHub:** one pane for circularity hub items and orders. Press `9` to open it,
  then `v` to switch between **Items** and **Orders** from lists or details.
  Each subview keeps its own search, filters, sort and page; returning to CHub
  restores the last subview. Tab moves directly between Files, CHub and Catalog.
  Item details, ordering with confirmation and deletion remain available in Items; order details are in
  Orders. Copying with `Y` uses the matching `hub items` or `hub orders` command.
- **Catalog:** press `0` (`C` also works), or use Tab after CHub, to browse product catalog
  items. Search, filter, sort, page through results, open details, create with
  `n`/`N`, edit with `e`/`E`, delete with confirmation, and copy IDs or CLI commands
  with `y`/`Y`. Forms use your instance's object-field definitions with catalog
  field prefixes; object-only requirements such as a barcode do not apply.
  Updates preserve fields you do not change, including fields the form cannot
  edit. Catalog changes do not modify objects previously created from an item.
  Details preview images from `catalog_object_picture` or other image attachment
  fields, using the same terminal image support as objects. Press `p` to hide or
  show the preview, `[`/`]` to browse images, or `O` to open the selected image
  in your system viewer. Press `b` to create an object from the selected item.
  The product catalog feature and appropriate permissions are required; a
  permission error does not prevent using other tabs. The `1`–`8` shortcuts
  are unchanged, and Settings remains last.
- **Browse:** select rows with `↑`/`↓`; press `j` for the next page and `k` for the previous page (Page Down/Up and `]`/`[` also work). Search with `s` (or `/`; persons use the server's quick search), `enter` opens details, `h` shows history. In details, history, help and Settings, `j`/`k` move down/up instead. The footer shows "page X of Y" where the API reports a total. `esc` cancels a request that is still loading.
- **Filter and sort:** `f` takes the same filters as `--filter` (one `field op value` per line) and a sort such as `-updated_at`, where the API supports them: objects, rooms, locations, rental cases and the circularity hub. Persons and users can only be sorted. `esc` clears the search, filter and sort.
- **Copy:** `y` copies the selected record's ID. `Y` copies the CLI command for the current view, e.g. `seventhings objects list --filter 'inventory_name like Laptop' --sort -updated_at`. Copying uses OSC 52, which also works over SSH; in tmux, turn on `set-clipboard`.
- **Pictures:** details show the record's picture, and the Files tab previews images. `p` hides or shows them. For multiple images, `[` and `]` select the previous/next image (wrapping at the ends); the caption shows the current position. Only selected images are fetched and cached. `O` opens the selected image or file in your system's default viewer; over SSH, use `D` in the Files tab to download it instead. In lists, `[`/`]` still page through records. The best supported format is detected automatically:
  - full resolution with the [kitty graphics protocol](https://sw.kovidgoyal.net/kitty/graphics-protocol/) (kitty, Ghostty, WezTerm)
  - full resolution with iTerm2 inline images (iTerm2, and VS Code with `terminal.integrated.enableImages` turned on)
  - full resolution with Sixel (Windows Terminal, Konsole, foot, xterm)
  - colored half-block characters everywhere else, including tmux, macOS Terminal and Alacritty

  Set `SEVENTHINGS_IMAGES` to `kitty`, `iterm2`, `sixel`, `blocks` or `off` to override the detection (default `auto`).
- **Settings:** the last tab (`,`) shows the active profile and lets you set the page size (rows per page, default 50, at most 100) and the rate limit, log out, and switch between configured profiles. Profile switching clears tenant-specific data and opens login if needed. Explicit profile, URL and credential overrides prevent switching; Settings explains which override to remove. Settings cannot change while a write is pending. Both numeric settings are saved to the profile and preserved on login; `--rate-limit` and `SEVENTHINGS_RATE_LIMIT` still take precedence. Outside the UI, use `seventhings config set <profile> --profile-page-size N`.

Failed form submissions keep their entered values for correction and manual
retry. Writes are never retried automatically after a network failure; check
whether the operation succeeded before submitting again. Duplicate mutations
are blocked while a write is pending. Downloads ask before replacing an existing
file.

Forms and tables adapt to terminal size (minimum 40 columns × 16 rows). `?` opens
scrollable help. Date inputs require a real `YYYY-MM-DD` date; datetimes also
accept `YYYY-MM-DDTHH:MM[:SS]`, a space in place of `T`, and RFC 3339 timezones.

Press `?` for all keys.

## Development

```sh
go test -race ./...
golangci-lint run ./...
govulncheck ./...
goreleaser release --snapshot --clean --skip=sign   # local release build
```

Releases are created by pushing a `vX.Y.Z` tag; see `.github/workflows/release.yml`.

## License

MIT
