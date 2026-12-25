# Local app catalog

[Issue #34](https://github.com/Florian-Cullmann/runmybox/issues/34) · [APP-03 and APP-06](../requirements.md#applications-and-virtualization) · [CORE-03](../requirements.md#project-principles-and-operating-context) · [Q-21](../open-questions.md#applications-and-virtualization)

The [Go catalog](../../catalog/) checks static files from a local directory, including media delivered offline. The [review command](../../cmd/catalog/) reads a separate installation inventory for comparison. It has no Docker connection, installer, grant writer or network client.

## How to test

Use Go 1.25 or newer on macOS or Linux. Run the sections in order in one shell from the repository root. The example creates a new directory, generates two independent test keys in memory and writes fictional packages, test records and local data. No production key, service or registry is involved.

### Browse and export

```sh
work=$(mktemp -d)
example="$work/example"
go build -o "$work/catalog" ./cmd/catalog
runmybox_catalog() { "$work/catalog" -home "$example" "$@"; }
runmybox_catalog demo
runmybox_catalog refresh
runmybox_catalog list
runmybox_catalog list gal
runmybox_catalog show friends gallery
runmybox_catalog compose runmybox gallery linux/arm64
cksum "$example/installed.json"
```

`list` searches cached IDs and names without opening a source. The full list includes Timer on two platforms. Searching for `gal` shows Gallery twice. Only the RunMyBox entry matches the installed sample. The community publisher requires confirmation of each version and revision.

The last catalog command exports this exact restricted Compose example for [#32](https://github.com/Florian-Cullmann/runmybox/issues/32). Importing that JSON alone conveys no review status, runtime identity or permissions.

```json
{"services":{"app":{"image":"registry.example.invalid/demo/gallery@sha256:8e0389c5eac17a7f7c2b869a946a844d5ca13cb74b7f4b25c20f13d47054d2df","platform":"linux/arm64"}}}
```

### Interrupt an update and compare offline

```sh
feed="$example/feeds/runmybox"
mv "$feed" "$example/v1"
mv "$example/v2" "$feed"
mv "$feed/packages/gallery.json" "$example/withheld.json"
runmybox_catalog refresh runmybox  # expected failure
runmybox_catalog show runmybox gallery
mv "$example/withheld.json" "$feed/packages/gallery.json"
runmybox_catalog refresh runmybox
mv "$example/feeds" "$example/offline"
runmybox_catalog list
runmybox_catalog show runmybox gallery
cksum "$example/installed.json"
```

The incomplete update reports the missing package, retains catalog 1 and preserves the previous successful check time. Once complete, catalog 2 remains visible with both sources disconnected. The inventory checksum stays the same.

| Gallery | Installed sample | Catalog 2 request |
| --- | --- | --- |
| Upstream and package | 1.0 r1 | 1.1 r2 |
| Image digest prefix | `8e0389c5` | `aa713dad` |
| Photos at `/data/photos` | Read-only | Read/write, requires approval |
| Local manifest | Digest matches | Download required |

The example checks files named by SHA-256 under `images/`. Missing, unreadable or mismatched manifests require a download. The sample bytes model manifest availability only. Verifying actual image indexes, configuration, layers, settings and effective grants before deployment belongs to [#35](https://github.com/Florian-Cullmann/runmybox/issues/35).

### Check revocations

```sh
mv "$example/offline" "$example/feeds"
mv "$feed" "$example/v2"
mv "$example/v3" "$feed"
runmybox_catalog refresh runmybox
runmybox_catalog show runmybox gallery
runmybox_catalog compose runmybox gallery linux/arm64  # expected failure
cksum "$example/installed.json"
```

Catalog 3 flags both the installed revision and the candidate. Export fails. The sample installation stays intact. The community source is independent.

## Operating the local check

- `refresh [source]` checks one or all configured sources manually. Failure returns a nonzero exit status. Other sources still run.
- `run` starts the foreground scheduler. It polls local preferences every minute, checks each source on first use and then every 24 hours from its last attempt. Stop with Ctrl+C. `check` runs one scheduler pass. No background service is installed.
- Set `"disableScheduled": true` on a source in `sources.json` to skip automatic checks. Manual refresh and offline inspection remain available.
- `list [query]`, `show SOURCE ID` and `compose SOURCE ID PLATFORM` recheck the cached bytes. Expired metadata warns that new versions and revocations may be unknown. No verified copy means the source is unavailable. A missing platform or revoked revision blocks export.

## Review and verification

Follow the [package review policy](package-trust.md#catalog-refresh-and-offline-use) for each upstream release or changed digest. Check origin, requested access, migrations, installation, upgrade and recovery for each listed platform. Record the upstream version and issue a higher package revision for any changed bytes. The local checker validates the publisher's records. An actual app test remains a separate review.

1. Provision `sources.json` separately from release files. Each entry supplies an ID, publisher, directory and independently verified base64 Ed25519 public key. Reserve `runmybox` for the system root. Other IDs are community sources. Keep keys distinct. Only the active key can authenticate an incoming release. During a planned key change retain the old public key in `previousKeys` for cache reads until a new release is verified.
2. [Format 1](../../catalog/format.go) uses compact Go JSON in field order. The detached raw `release.sig` signs the exact `release.json` bytes. The release binds source, version, expiry and the length and SHA-256 of `index.json`. The index lists revocations and pins each `packages/<id>.json` by length and hash. Unknown, duplicate and ambiguous fields fail verification.
3. Each package declares identity, folder requests and platform test records. The restricted definition allows only one `app` service with an explicit registry, pinned image and platform. Multiple platforms require an index digest. The example limits folder requests to named resources under `/data`. No host paths, privileged mode, ambient inputs or Compose tooling are involved.
4. The [cache](../../catalog/cache.go) serializes writers per source. It records an in-progress check, stages all files in memory and replaces one local state file by atomic rename after verification. An interrupted or failed check keeps the last accepted release. The highest catalog version, package revision history and known revocations survive restarts and removed entries. An identical release only updates check status. Older versions, rewritten revisions, mixed files and expired candidates fail.

Keep the configuration and cache on trusted private local storage, separate from delivery directories. The clock and local state are trusted. Losing or rolling back that state loses rollback protection. The format, test platform choices, distribution channel and production key management remain [open](../open-questions.md#applications-and-virtualization). The example uses Go's Ed25519 and SHA-256 implementations. It does not implement automatic root rotation or a production publishing service.

## Automated checks

Run `go test -race ./catalog ./cmd/catalog` for generated releases, key transitions, invalid definitions, rejected updates, interruption, expiry, scheduling, comparison and offline export. Use `go test ./...` and `go vet ./...` for the repository checks.
