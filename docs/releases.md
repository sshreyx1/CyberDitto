# Releases and how to verify them

Every release is built by `.github/workflows/release.yml` from a `v*.*.*`
tag, on GitHub's hosted runners. Nothing is built on a developer machine,
and no long-lived signing key exists: artefacts are signed with Sigstore
keyless signing, where the signer identity is the release workflow itself.

## What a release contains

| Artefact | Where | Signed | SBOM | Provenance |
|---|---|---|---|---|
| `cyberditto-api` image (API, migrate, MCP) | `ghcr.io/sshreyx1/cyberditto-api` | cosign | SPDX, attested | SLSA (GitHub attestation + BuildKit) |
| `cyberditto-web` image (console and site) | `ghcr.io/sshreyx1/cyberditto-web` | cosign | SPDX, attested | SLSA |
| `cyberditto-lab` image (labd, QEMU, agent) | `ghcr.io/sshreyx1/cyberditto-lab` | cosign | SPDX, attested | SLSA |
| Collector (`cyberditto-collector-windows-amd64.exe`) and MCP binaries | GitHub release | `SHA256SUMS` signed with cosign | per image | SLSA |

## Verify an image

Requires [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 2.x.

```sh
VERSION=2.0.0
for name in api web lab; do
  cosign verify "ghcr.io/sshreyx1/cyberditto-$name:$VERSION" \
    --certificate-identity-regexp '^https://github.com/sshreyx1/CyberDitto/\.github/workflows/release\.yml@refs/tags/v' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com
done
```

A passing check prints the verified signature payload. Any other identity
(a fork, a different workflow, a branch instead of a tag) fails.

The SBOM attached to an image:

```sh
cosign verify-attestation --type spdxjson "ghcr.io/sshreyx1/cyberditto-api:$VERSION" \
  --certificate-identity-regexp '^https://github.com/sshreyx1/CyberDitto/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  | jq -r '.payload' | base64 -d | jq '.predicate.packages | length'
```

Build provenance, with the GitHub CLI:

```sh
gh attestation verify "oci://ghcr.io/sshreyx1/cyberditto-api:$VERSION" --repo sshreyx1/CyberDitto
```

Pin images by digest in production: `cosign verify` prints the digest it
checked, and `CD_VERSION` accepts `2.0.0@sha256:...`.

## Verify the collector

The collector runs on the machine you want a twin of, so check it before
running it. Download `cyberditto-collector-windows-amd64.exe`,
`SHA256SUMS` and `SHA256SUMS.sigstore.json` from the release, then:

```sh
cosign verify-blob SHA256SUMS --bundle SHA256SUMS.sigstore.json \
  --certificate-identity-regexp '^https://github.com/sshreyx1/CyberDitto/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c SHA256SUMS
gh attestation verify cyberditto-collector-windows-amd64.exe --repo sshreyx1/CyberDitto
```

On Windows without `sha256sum`:

```powershell
(Get-FileHash .\cyberditto-collector-windows-amd64.exe -Algorithm SHA256).Hash.ToLower()
```

and compare it with the line in `SHA256SUMS`.

## Making a release (maintainers)

1. Everything for the release is merged to `main` and CI is green.
2. Update `docs/PROGRESS.md` and the changelog section of the release notes.
3. Tag from `main` and push the tag:

   ```sh
   git tag -s v2.0.0 -m "CyberDitto 2.0.0"
   git push origin v2.0.0
   ```

4. The workflow builds, signs and publishes. Check it with the commands
   above before announcing the release.

GHCR packages are private when first created: make the three packages
public in the repository's package settings after the first release.
