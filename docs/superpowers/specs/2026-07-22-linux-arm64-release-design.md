# Linux ARM64 Release Design

## Goal

Extend the existing GitHub Actions release workflow so each tag or manual run also builds and publishes a Linux ARM64 (aarch64) archive.

## Scope

- Preserve the existing Linux AMD64, Windows AMD64, and macOS AMD64 release artifacts.
- Add one Linux ARM64 target.
- Keep the existing `v*` tag and manual triggers, Go version, static build settings, ZIP packaging, configuration template, and GitHub Release upload behavior.
- Do not add Windows ARM64 or macOS ARM64 artifacts.

## Workflow Design

Replace the Cartesian `goos`/`goarch` matrix with an explicit `matrix.include` target list:

- `linux/amd64`
- `linux/arm64`
- `windows/amd64`
- `darwin/amd64`

Each target continues to feed `GOOS` and `GOARCH` into the existing build step. Go names the aarch64 architecture `arm64`, so the new archive will be named:

`gosql-executor-<version>-linux-arm64.zip`

The archive will contain the versioned Linux ARM64 executable and `config.yaml.example`, matching the existing release format.

## Failure Behavior

GitHub Actions matrix jobs remain independent. If the ARM64 cross-compilation or packaging fails, that matrix entry fails and the workflow reports the release build as failed. No architecture-specific fallback is needed because the project already builds with `CGO_ENABLED=0`.

## Verification

1. Parse the updated workflow as YAML.
2. Confirm the explicit matrix contains exactly the four intended platform/architecture pairs.
3. Cross-compile locally with `GOOS=linux`, `GOARCH=arm64`, and `CGO_ENABLED=0`.
4. Confirm the resulting binary reports an ARM64/aarch64 machine type.
5. Run `go test ./...` to detect unrelated compilation regressions across the host target.
