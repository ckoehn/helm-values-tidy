# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-03

### Added

- Unknown keys that are close to a key the chart defines at the same level show
  a suggestion: `(did you mean …?)` in text output, a `suggestion` field in JSON.
- `--fail-on KINDS` (`unknown`, `redundant`; comma-separated or repeated) makes
  the tool exit with code 2 when there are findings of those kinds, for use in CI.
  Errors still exit with code 1.
- Use the chart's `values.schema.json` (and those of subcharts): keys it declares
  are no longer reported as unknown even if `values.yaml` leaves them out, and maps
  it leaves open (`additionalProperties`, `patternProperties`, or no properties)
  are treated as free-form. The schema never adds findings. `--no-schema` turns
  this off.
- `-w, --write` removes redundant values from the values file (exactly one `-f`).
  It only deletes whole lines (the key, its value and its comment), removes maps
  that end up empty, keeps keys in flow maps or involving YAML anchors (with a
  note on stderr), and checks that no other value changes before writing.

### Changed

- `make demo-remote` uses cert-manager (which has a values schema) instead of
  bitnami/nginx.

## [0.1.0] - 2026-11-27

### Added

- Report values that equal the chart default (**redundant**) and keys the chart
  doesn't define (**unknown**), as text or JSON (`-o, --output`).
- Load charts from a local directory, `.tgz`, `repo/name`, URL or `oci://`, with
  `--version` and `--repo`.
- Merge multiple values files (`-f, --values`, repeatable) the same way Helm does.
- Check subchart values (including aliases) and subchart `global`s.
- Treat maps whose chart default is `{}` or `null` as free-form, so their keys are
  never reported as unknown.
- `--free-form PATH` (repeatable) to treat a map as free-form even when its chart
  default isn't empty. Keys at or below it are never unknown, but values that equal
  the default are still reported as redundant. A `*` segment matches any single key,
  e.g. `--free-form '*.labels'`.
- `-V, --tool-version` prints the helm-values-tidy version (`--version` is
  already the chart version). The version is also shown in `--help`.
- Prebuilt binaries for Linux, macOS and Windows (amd64 and arm64) attached to
  each GitHub release, with checksums and build provenance attestations.
- Standard command-line flags: short flags take one dash (`-f`, `-o`, `-V`) and
  long flags two (`--values`, `--output`, `--version`, `--repo`). Flags may also
  come after `CHART`.

[Unreleased]: https://github.com/ckoehn/helm-values-tidy/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/ckoehn/helm-values-tidy/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/ckoehn/helm-values-tidy/releases/tag/v0.1.0
