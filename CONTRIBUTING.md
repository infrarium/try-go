# Contributing to try-go

try-go prints a shell snippet for the calling wrapper to `eval`. It never
changes the calling shell's directory; the wrapper does that.

## Build and test

```sh
make test    # go test ./...
make vet     # go vet ./...
make fmt     # gofmt -l -w .
make build   # build ./try-go
```

`make help` lists every target. A bare `make` prints that list.

## Golden frames

The selector's pinned frames live in `internal/ui/testdata/*.golden` and are
compared exactly. After an intentional layout change, regenerate them:

```sh
go test ./internal/ui/ -update
```

Read the diff before you commit it. `-update` is defined only by that
package's test binary, so `go test ./... -update` fails everywhere else with
"flag provided but not defined". Scope it to the package.

## Invariants

A patch must not break these. The tests guard them.

- stdout carries only the eval-able snippet. Help, the version, the TUI and
  git chatter go to stderr. Anything else on stdout gets `eval`d by the
  wrapper.
- Exit codes are a contract: `0` success, `1` cancelled, `2` usage, `3`
  failure.
- `internal/ui` stays pure. It yields a selection and never touches the
  shell or the filesystem; `main` renders it.
- The rendered frame keeps its height, and the golden frames carry no
  trailing newline.

## Commits

History is signed with the maintainer's GPG key under the
`teral <gitstuff@infrarium.dev>` identity. Sign yours with `git commit -S`;
the maintainer verifies the signature before merging.

## Sending a patch

Open a pull request on GitHub (`infrarium/try-go`) or GitLab
(`infrarium/try-go`) — the repository is hosted on both and they mirror the
same `master`. For something small, a patch by email is fine.

A good patch is focused, with a test that fails without it, and
`make test && make vet` green.

`AGENTS.md` at the repository root has the architecture, the directory map
and the conventions. Start there.

## Releasing

`VERSION` carries the release number (`0.1.0`), and the tag is the bare
`v`-prefixed version (`v0.1.0`).

```sh
make fmt && make vet && make test     # gate
make dist                             # dist/try-go-{linux,darwin}-{amd64,arm64} + SHA256SUMS
git tag -s v0.1.0 -m "try-go 0.1.0"   # signed tag on the release commit
git push origin master v0.1.0         # pushes to both hosts
```

Then attach the four binaries and `dist/SHA256SUMS` as release assets on
each host — one release per host, same tag, same assets:

**GitHub**

```sh
gh release create v0.1.0 dist/try-go-* dist/SHA256SUMS \
  --repo infrarium/try-go --title "try-go 0.1.0" --generate-notes
```

**GitLab**

```sh
glab release create v0.1.0 dist/try-go-* dist/SHA256SUMS \
  --repo infrarium/try-go --name "try-go 0.1.0" --notes "try-go 0.1.0"
```

The web UI (`Releases` → `New release` on the tag, then attach files) does
the same if you prefer. Publishing the same tag and assets on both hosts is
the release — a GitHub-only release is incomplete.
