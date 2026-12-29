# Signed Update Manifest

The application verifies release manifests with an embedded Ed25519 public key at `internal/update/update-ed25519-public.pem`. The matching private key is maintained separately and is not included in the source ZIP or EXE.

## Private key handling

- Keep `InstaBoxControlCenter_ed25519_private.pem` offline or in an approved secrets vault.
- Never commit it, email it, place it in the application data directory or include it in a release ZIP.
- Restrict access to the release signer.
- If the private key is compromised, rotate the key by building a new application with a new pinned public key; do not silently replace the public key over the same unsigned channel.

## Manifest payload

Create a JSON file similar to `tools/release-manifest.example.json`. Set the actual HTTPS artifact URL, SHA-256, version, channel and publication time. Optionally set `sizeBytes` to the exact executable length; v2.0.0 checks it when present and independently enforces a 128 MiB maximum.

```powershell
Get-FileHash .\dist\InstaBoxControlCenter_v2.0.0.exe -Algorithm SHA256
```

## Sign the manifest

From the project root:

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\sign-release-manifest.ps1 `
  -PrivateKeyPath 'D:\Secure\InstaBoxControlCenter_ed25519_private.pem' `
  -PayloadPath '.\tools\release-manifest.json' `
  -OutputPath '.\dist\manifest.signed.json'
```

The script calls `go run ./cmd/signmanifest`. The signer validates the manifest before signing the canonical JSON payload.

## Publish and configure

1. Publish the EXE and signed manifest at an HTTPS location you control.
2. In Control Center, open **Diagnostics & updates**.
3. Set the HTTPS manifest URL and save it.
4. Click **Check signed update**.
5. Choose **Download & verify**. The application streams the artifact into its local `updates` folder, checks the signed SHA-256 and Windows x64 PE format, then promotes it only after validation.
6. Create a full encrypted migration backup, close Control Center, open the staging folder and manually run the verified executable. The application never replaces its running EXE.

The application intentionally does not silently overwrite the running EXE. Updates remain user-confirmed/manual in v2.0.0; no background updater service or scheduled task is installed.

Embedded public-key PEM SHA-256 fingerprint:

```text
4402becad3df6819f172c0e9402c8dfc9fe12763c45556af748f339e0c59ae40
```

Compare this fingerprint with the public key shipped in your source tree before trusting a release-signing private key.
