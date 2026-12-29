# SSH aliases — current guide

The Control Center generates standard Windows OpenSSH aliases using InstaBox's direct API. It does not invoke the InstaBox CLI and does not read or switch a global CLI login.

## Prerequisites

- Windows OpenSSH Client, including `ssh.exe` and `ssh-keygen.exe`.
- A connected InstaBox workspace API key with `machines:write` scope.

## Generate an alias

1. Open **SSH aliases**.
2. Select a real provider-backed machine.
3. Enter a local alias such as `myvps1`.
4. Click **Generate / update alias**.
5. The application creates or reuses an Ed25519 key pair dedicated to that workspace, then calls `POST /v1/machines/{id}/connections` with that workspace's API key, the public key, `ttlSeconds: 86400` and an idempotency key.
6. The application requests a 24-hour provider-issued user certificate, saves the returned certificate, adds provider host-CA trust to a marked `known_hosts` block, and writes a managed Host block in `%USERPROFILE%\.ssh\config`.

Then run:

```powershell
ssh myvps1
```

## Certificate renewal

Certificates are requested with a 24-hour lifetime (`ttlSeconds: 86400`) through the selected workspace API key. The app records the provider-returned `expiresAt`; the actual provider expiry remains authoritative. Certificates are refreshed directly after a provider-verified resume. You can also select a machine and click **Refresh certificate**. After a provider-enforced runtime cooldown, the optional one-shot auto-connect feature refreshes the certificate before opening one SSH terminal attempt. No global CLI account is involved. The SSH center classifies a certificate as expiring soon only inside the final two hours of its tracked lifetime. See [Runtime cooldown manager](COOLDOWN_MANAGER_GUIDE.md).

## Security

- Each workspace has a distinct local Ed25519 key pair. Private keys remain in the user's `.ssh` directory.
- API keys remain in Windows Credential Manager and are never written to SSH config, known_hosts or SQLite.
- Only app-managed SSH config and host-CA blocks are replaced or removed; unrelated user entries are preserved.
- Treat private keys, user certificates and SSH config as access material.
