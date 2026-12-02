# helm-values-tidy

[![CI](https://github.com/ckoehn/helm-values-tidy/actions/workflows/ci.yml/badge.svg)](https://github.com/ckoehn/helm-values-tidy/actions/workflows/ci.yml)

Find the dead weight in your Helm values files.

`helm-values-tidy` compares your `values.yaml` against the defaults of the chart
it's used with and reports:

- **Redundant** settings – values that are exactly the chart default and can be removed
- **Unknown** settings – keys the chart doesn't define at all (typos, leftovers from older chart versions)

It works with local and remote charts and understands subcharts, aliases and globals.

## Installation

### Prebuilt binaries

Download the archive for your platform (Linux, macOS or Windows; amd64 or arm64)
from the [releases page](https://github.com/ckoehn/helm-values-tidy/releases),
unpack it and put `helm-values-tidy` somewhere on your `PATH`. For example:

```sh
VERSION=0.2.0 OS=linux ARCH=amd64   # OS: linux or darwin, ARCH: amd64 or arm64
curl -fsSLO "https://github.com/ckoehn/helm-values-tidy/releases/download/v${VERSION}/helm-values-tidy_${VERSION}_${OS}_${ARCH}.tar.gz"
tar -xzf "helm-values-tidy_${VERSION}_${OS}_${ARCH}.tar.gz" helm-values-tidy
sudo install helm-values-tidy /usr/local/bin/
```

Each release has a `checksums.txt` and build provenance attestations, so you can
check a download before using it:

```sh
sha256sum --ignore-missing -c checksums.txt        # macOS: shasum -a 256 --ignore-missing -c checksums.txt
gh attestation verify helm-values-tidy_*.tar.gz --repo ckoehn/helm-values-tidy
```

The macOS binaries aren't signed by Apple. If you downloaded one with a browser and
macOS refuses to run it, remove the quarantine flag:
`xattr -d com.apple.quarantine helm-values-tidy`.

### With Go

Requires Go 1.27 or newer.

```sh
go install github.com/ckoehn/helm-values-tidy@latest
```

Or from a checkout of this repository:

```sh
make install     # installs into $GOBIN (or $GOPATH/bin)
# or
make build       # builds ./bin/helm-values-tidy
```

## Usage

```
helm-values-tidy [flags] CHART

  -f, --values FILE     values file (repeatable, merged in order like helm)
      --version VER     chart version constraint
      --repo URL        chart repository URL
  -o, --output FMT      text (default) or json
      --free-form PATH  treat PATH as a free-form map: keys at or below it are
                        never unknown (repeatable, * matches one key)
      --fail-on KINDS   exit with code 2 if there are findings of KINDS:
                        unknown, redundant (comma-separated or repeated)
      --no-schema       ignore the chart's values.schema.json
  -w, --write           remove redundant values from the values file
                        (needs exactly one -f)
  -V, --tool-version    print the helm-values-tidy version and exit
```

Short flags take one dash (`-f`), long flags two (`--values`). Flags may also
come after `CHART`. `--version` is the *chart* version; use `-V` for the version
of helm-values-tidy itself.

`CHART` can be anything `helm install` accepts:

```sh
helm-values-tidy -f values.yaml ./my-chart                    # local directory
helm-values-tidy -f values.yaml my-chart-1.2.3.tgz            # packaged chart
helm-values-tidy -f values.yaml bitnami/nginx --version 25.2.0  # repo from `helm repo add`
helm-values-tidy -f values.yaml nginx --repo https://charts.bitnami.com/bitnami
helm-values-tidy -f values.yaml oci://registry-1.docker.io/bitnamicharts/nginx
```

Repository and registry credentials are read from your regular Helm configuration.

### Example

Using [`testdata/cert-manager-values.yaml`](testdata/cert-manager-values.yaml)
(this is what `make demo-remote` runs):

```console
$ helm-values-tidy -f testdata/cert-manager-values.yaml --version v1.21.3 \
    oci://quay.io/jetstack/charts/cert-manager
Chart: cert-manager@v1.21.3

Redundant (equal to chart default): 5
  crds.keep = true
  image.pullPolicy = IfNotPresent
  maxConcurrentChallenges = 60
  nodeSelector["kubernetes.io/os"] = linux
  prometheus.enabled = true

Unknown (not defined by chart): 3
  legacyKey = 1
  podDnsPolcy = None  (did you mean podDnsPolicy?)
  replicaCont = 2  (did you mean replicaCount?)
```

The file also sets keys such as `image.digest`, `podDnsPolicy` and
`nodeSelector.disktype`. cert-manager's `values.yaml` doesn't define them, but its
[values schema](#values-schema) does, so they aren't reported. With `--no-schema`
they would show up as unknown.

With `-o json` (shortened):

```json
{
  "chart": "cert-manager@v1.21.3",
  "redundant": [
    { "path": "crds.keep", "value": true },
    { "path": "image.pullPolicy", "value": "IfNotPresent" },
    ...
  ],
  "unknown": [
    { "path": "legacyKey", "value": 1 },
    { "path": "podDnsPolcy", "value": "None", "suggestion": "podDnsPolicy" },
    { "path": "replicaCont", "value": 2, "suggestion": "replicaCount" }
  ]
}
```

Report data goes to stdout and download progress to stderr, so the JSON output
can be piped straight into `jq`. The exit code is `0` on success, regardless of
findings, and `1` on errors.

### Using in CI

Add `--fail-on` to make findings fail the build. The report is still printed in
full, followed by a one-line summary on stderr, and the exit code is `2`. Errors
still exit with `1`, so a script can tell the two apart.

```sh
helm-values-tidy -f values.yaml --fail-on unknown ./my-chart            # typos and stale keys
helm-values-tidy -f values.yaml --fail-on unknown,redundant ./my-chart  # also dead weight
```

### Removing redundant values

`-w` (`--write`) deletes the redundant values from the values file:

```sh
helm-values-tidy -w -f values.yaml ./my-chart
git diff values.yaml   # review what was removed
```

- Only **redundant** values are removed. Unknown keys are left alone: they are
  often typos that should be fixed, not deleted.
- Only whole lines are deleted: the key, its value and the comment lines directly
  above it. Everything else in the file stays exactly as it was, including
  formatting, quoting, blank lines and other comments.
- If every key of a map is removed, the map key goes too. An empty `image:`
  would be `null`, which in Helm removes the chart's defaults.
- Values that can't be removed by deleting lines are kept, with a note on stderr:
  keys inside one-line flow maps (`image: {tag: "1.25"}`), and keys involving YAML
  anchors, aliases or `<<` merge keys.
- It needs exactly one `-f`. With several files, removing a key from one of them
  could bring back a different value from another.
- Before writing, the new file is parsed and compared with the old values minus
  the removed keys. If anything else would change, the file is left untouched
  and the tool exits with `1`.
- The report printed to stdout (and `--fail-on`) describes the file *before* the
  change. Commit first, or keep a copy, so you can review the result.

## How values are compared

| Situation | Result |
| --- | --- |
| Value equals the chart default | Redundant |
| Key doesn't exist in the chart defaults | Unknown |
| Key below a default that is `{}` or `null` (e.g. `podAnnotations`, `nodeSelector`) | Ignored – free-form map |
| Key at or below a `--free-form` path that the chart doesn't define | Ignored – free-form map |
| Key not in the defaults but declared in the chart's `values.schema.json` | Ignored – keys below it are checked against the schema |
| Key not in the defaults, in a map the schema leaves open | Ignored – free-form map |
| Your value is `null` | Ignored – Helm's way of removing a default |
| Map vs. scalar type mismatch | Ignored |

- Lists are compared as a whole; order matters.
- `1` and `1.0` are considered equal.
- Keys containing dots are shown quoted, e.g. `podAnnotations["prometheus.io/scrape"]`.
- An unknown key that is close to a key the chart defines at the same level (at most
  two typos, transposed letters or a different case) comes with a suggestion:
  `did you mean …?` in text output, a `suggestion` field in JSON.

### Free-form maps with defaults

Some charts ship a *non-empty* default for a map you're meant to extend, e.g.
`nodeSelector: {kubernetes.io/os: linux}` or `commonLabels: {app: foo}`. Every key
you add there would show up as unknown. Mark such maps with `--free-form`:

```sh
helm-values-tidy -f values.yaml --free-form nodeSelector --free-form '*.labels' ./my-chart
```

- Keys at or below a free-form path are never reported as unknown, at any depth.
- Keys that equal the chart default are still reported as redundant.
- Paths use the same syntax as the output: `a.b`, and `a["x.y"]` for keys with dots.
- A `*` segment matches exactly one key, so `*.labels` matches `db.labels` but
  not `db.web.labels` or the top-level `labels`.
- The flag can be repeated. A malformed path is an error.

### Values schema

If a chart ships a `values.schema.json`, it is used to recognize more keys. It
can only remove Unknowns, never add them. Use `--no-schema` to ignore it.

- Keys the schema declares (`properties`) aren't unknown, even if `values.yaml`
  leaves them out (e.g. commented-out options). If the schema declares
  properties below such a key, those are checked too.
- A map is open, like a `--free-form` path, if its schema has
  `additionalProperties` set to `true` or a schema, has `patternProperties`, or
  declares no properties at all (e.g. `{"type": "object"}`). This also covers maps
  with a non-empty default such as `nodeSelector: {kubernetes.io/os: linux}`.
- A map whose schema lists `properties` but doesn't mention `additionalProperties`
  is *not* treated as open. JSON Schema would allow extra keys there, but many
  schemas leave the keyword out, and treating them as open would hide typos.
- Local `$ref`s (`#/$defs/…`, `#/definitions/…`) are followed, and `allOf`,
  `anyOf` and `oneOf` branches are combined. Remote `$ref`s are not downloaded.
- Subchart schemas apply under the subchart's alias, like their values.
- Values are not validated against the schema; `helm install` does that.
- A schema that isn't valid JSON is skipped with a warning on stderr.

### Subcharts

- Subchart values are checked under the dependency's alias (or name).
- If the parent chart overrides a subchart default, the override is the default.
- `global` values from all subcharts are recognized.
- Dependency `condition`s and `tags` are ignored, so settings for currently
  disabled subcharts are not reported as unknown.

## Development

```sh
make help        # list all targets
make check       # vet, lint, tests, gofmt check
make test        # unit tests
make cover       # tests with coverage summary
make demo        # run against the bundled test chart (with DEMO_FLAGS)
make demo-remote # run against a pinned cert-manager (needs network)
make demo-write  # run --write on a copy of testdata/values.yaml and show the diff
make build       # binary in ./bin
make snapshot    # release archives in ./dist (GoReleaser dry run)
```

`testdata/parent` is a small chart with an aliased subchart, and
`testdata/values.yaml` exercises every comparison rule – its comments describe the
expected result for each key when run with the `DEMO_FLAGS` from the Makefile
(`--free-form nodeSelector --free-form '*.labels'`). Run `make demo DEMO_FLAGS=` to
see the same file without them.

`make demo-remote` checks `testdata/cert-manager-values.yaml` against
cert-manager pinned to `REMOTE_VERSION` (pulled from its OCI registry). Its
schema declares many keys that its `values.yaml` leaves out, so it also shows
the schema support. That file's comments describe the expected results for that
chart version; add `REMOTE_FLAGS=--no-schema` to see the difference. When you bump `REMOTE_VERSION`, re-check them and the
"Example" output above.

See [CHANGELOG.md](CHANGELOG.md) for notable changes and
[AGENTS.md](AGENTS.md) for architecture notes
and conventions.

### Releasing

Releases are built by the [Release workflow](.github/workflows/release.yml) when a
`v*` tag is pushed. It reruns CI, builds the binaries with GoReleaser
([`.goreleaser.yaml`](.goreleaser.yaml)) and publishes a GitHub release whose notes
are the version's section from `CHANGELOG.md`.

1. Run `make check`, `make demo`, `make demo-remote` and `make snapshot`, and try a
   binary from `dist/`.
2. In `CHANGELOG.md`, rename `## [Unreleased]` to `## [X.Y.Z] - YYYY-MM-DD`, add a
   new empty `## [Unreleased]` above it and update the links at the bottom.
   `make release-notes VERSION=X.Y.Z` shows what the release page will say (the
   workflow fails if that section is missing).
3. Commit, push to `main` and wait for CI.
4. Tag and push: `git tag -a vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z`.
5. Check the release page, `go install github.com/ckoehn/helm-values-tidy@vX.Y.Z`
   and `helm-values-tidy -V`.

If the workflow fails, delete the tag (`git push --delete origin vX.Y.Z` and
`git tag -d vX.Y.Z`) and any partial release, fix the problem and tag again. Tags
like `vX.Y.Z-rc.1` are published as pre-releases.

When bumping GoReleaser, change `GORELEASER_VERSION` in the Makefile and `version`
in the workflow together.

## License

[MIT](LICENSE)
