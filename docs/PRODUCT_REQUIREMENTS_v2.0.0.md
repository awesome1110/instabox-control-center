# Product Requirements — v2.0.0 Secure Application Update Manager

This major-release addendum extends v1.9.0. It preserves all earlier VPS, automation, metrics, SSH, backup and security requirements.

## 1. Signed update discovery
- The application continues to accept only HTTPS manifest URLs without embedded credentials.
- The release manifest must verify against the Ed25519 public key pinned in the application.
- Manifest product, semantic version, channel, operating system, architecture, publication time and SHA-256 must validate before a release is shown.
- An optional signed `sizeBytes` field may declare the exact artifact length. When present it must be positive and no greater than 128 MiB for an actual downloadable release; zero is treated as unspecified in the example manifest only.
- Redirects during manifest or artifact retrieval must remain HTTPS and are limited to three hops.

## 2. Download and staging
- A newer signed release can be downloaded directly from its manifest URL to the application data directory under `updates/`.
- Downloads are bounded to 128 MiB, cancellable by application shutdown/context expiry, streamed to a temporary file in the destination directory and never loaded wholly into memory.
- The application checks HTTP status, optional signed byte length, SHA-256 and Windows PE format before promoting a download.
- The executable must be a valid PE32+ image with AMD64 machine type.
- Promotion uses a same-directory rename so an incomplete download is never presented as a staged release.
- A previously staged file is reused only if it still matches the signed SHA-256 and PE architecture.
- Failed, truncated, oversized, wrong-hash or wrong-architecture downloads are not promoted to the final staging filename.
- Progress is presented in the update UI; download completion reports the staged filename and verification result.

## 3. Installation and rollback policy
- The application never replaces its currently running executable.
- No silent install, automatic restart, Windows service, scheduled task, or background update agent is introduced.
- The user must create an encrypted migration backup before installing a new version, close Control Center, and manually launch the verified staged executable.
- The existing application data directory remains separate from the executable directory; an in-place application upgrade must not delete or overwrite user data.
- If the update is not newer than the running version, the download action is not offered.

## 4. Compatibility and preserved safeguards
- Preserve multiple InstaBox workspaces, account isolation, provider-backed inventory, confirmation-gated lifecycle actions and live-write authorization on interactive startup.
- Preserve provider-authoritative runtime/cooldown, no blind lifecycle POST replay, one-shot SSH reconnect behavior and 24-hour SSH certificate requests.
- Preserve foreground-only metrics polling and resource-alert evaluation; update checks/downloads must not start metrics polling.
- Preserve automation schedules/history, Fleet Intelligence, diagnostics redaction, automatic database backup policy and encrypted full migration backup.
- Preserve existing signed-manifest format. `sizeBytes` is optional for backward compatibility with already-published signed manifests.

## 5. Verification and acceptance
- Unit tests cover HTTPS enforcement, redirect policy, artifact size boundaries, hash mismatch, temporary-file cleanup, Windows PE/AMD64 validation, progress and already-staged artifact reuse.
- Require `go test ./...`, `go vet -unsafeptr=false ./...`, targeted race tests, Windows x64 GUI build, Windows test-binary cross-compilation, PE AMD64 verification and SHA-256 verification.
- Report full race-suite timeouts honestly; never claim a test passed if it was not completed.
- External acceptance remains required for Windows 11 UI/DPI/keyboard testing, real signed-feed download, install over v1.9.0, encrypted migration restore and 72-hour stability.
