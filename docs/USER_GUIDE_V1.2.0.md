# User Guide — InstaBox Control Center v1.2.0

## SSH connection center

Open **SSH connection center** from the sidebar. The page lists real provider-backed VPS machines and shows whether each has a configured alias and locally tracked SSH credentials. Demo records are excluded.

- **Configured aliases** shows machines with an alias recorded in the application.
- **Needs setup** shows machines without an SSH alias.
- **Credential issues** includes untracked/missing key material, missing certificates, unknown certificate expiry, expired certificates and certificates expiring within 24 hours.
- **Tracked certs >24h** shows local key/certificate files that exist and have a tracked expiry more than 24 hours away. This is local readiness, not proof that the remote gateway accepts the connection.
- Search matches the VPS name, SSH alias and workspace. Filters can be combined with search. The machine list includes Previous/Next pagination when needed.

Select a VPS to see its alias, gateway and certificate status.

## Test SSH handshake

Choose **Test SSH handshake** to make one non-interactive connection attempt using the configured OpenSSH alias. The test:

- Uses the current user's OpenSSH config and host-key policy.
- Disables password prompts (`BatchMode=yes`).
- Uses one connection attempt, a bounded connection timeout and disabled connection multiplexing.
- Does not allocate a pseudo-terminal.
- Sends no remote command and closes stdin immediately after authentication.
- Does not call the InstaBox pause/resume API or change VPS lifecycle state.
- Does not retry automatically.

A successful result means OpenSSH completed the authentication/session handshake and the non-interactive session exited. It does not prove every remote application workflow will work. Unknown or changed host keys remain failures; review the host key using your normal security process rather than weakening SSH verification.

## Other SSH actions

- **Run diagnostics** checks local OpenSSH availability, alias resolution, key/certificate file presence, certificate expiry, gateway DNS/TCP reachability and known-hosts presence. It does not attempt an SSH login.
- **Refresh certificate** requests one new provider-issued certificate for the selected VPS and updates managed OpenSSH configuration/trust. This is a user-initiated action.
- **Open terminal** launches one terminal using `ssh <alias>`.
- **Manage alias** opens the existing alias editor, which preserves unmanaged entries in the user's SSH config.

## Dashboard refinements

The Overview page's SSH setup card opens the SSH connection center with the Needs setup filter. The Recent operations button has a wider desktop label and a shorter compact label when space is limited. The footer indicates when more Overview content is available by scrolling.

## Existing operating safeguards

- Live lifecycle controls are enabled on interactive GUI startup; this does not submit a lifecycle operation.
- Manual pause/resume remains confirmation-gated and requires fresh provider state.
- Interrupted or ambiguous lifecycle operations are reconciled read-only and are never blindly replayed.
- Cooldown timestamps are provider-authoritative. Auto-connect after cooldown remains user-armed and one-shot; it does not resume a VPS.
- Use **Settings → Full migration backup** before reinstalling Windows or moving to another PC.

## Acceptance boundary

Automated tests, static analysis and Windows x64 cross-compilation do not replace real Windows visual testing, live SSH certificate/handshake testing, clean-profile restore or the 72-hour soak. See `RELEASE_ACCEPTANCE_v1.2.0.md`.
