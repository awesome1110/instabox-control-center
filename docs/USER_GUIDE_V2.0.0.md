# User Guide — v2.0.0

## Secure application updates

1. Open **Diagnostics & updates**.
2. Enter the HTTPS signed-manifest URL supplied by the release publisher and choose **Save update source**.
3. Choose **Check signed update**. The application verifies the Ed25519 signature with its embedded public key before showing release metadata.
4. If a newer release is available, choose **Download & verify**.
5. Wait for the download status to report that SHA-256 and Windows x64 PE validation succeeded.
6. Choose **Open staging folder** to inspect the staged installer.
7. Before installing, create an encrypted migration backup using **Backup manager**.
8. Close InstaBox Control Center and manually launch the verified staged installer.
9. Reopen the application and confirm workspaces, VPS inventory, schedules and SSH settings are present.

## What the updater does not do

- It does not install or replace the running executable.
- It does not run an update in the background or install a Windows service/task.
- It does not bypass Windows security prompts.
- It does not modify VPS lifecycle state, provider cooldowns or SSH settings.
- It does not treat SHA-256 alone as proof of trust: the release metadata must first pass the pinned Ed25519 signature check.

## Staging behavior

Verified downloads are stored in `<application data directory>\updates`. The staging filename includes the signed version and a prefix of the signed SHA-256. Incomplete `.part` files are temporary and are not valid installers. If the same version/hash has already been staged and still verifies, the application reuses it rather than downloading it again.

## Backup before upgrade

Use a full encrypted migration backup before installing a major release. Automatic database snapshots do not contain API credentials or SSH private keys and are not a substitute for the encrypted migration backup.
