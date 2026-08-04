# syphocli

[![Go Reference](https://pkg.go.dev/badge/github.com/s00500/syphocli.svg)](https://pkg.go.dev/github.com/s00500/syphocli)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A command-line client for **Synology Photos**: upload photos/videos, manage albums
(list, create, rename, delete, inspect), and control public share links — all from the
terminal. Talks directly to the (undocumented) Synology Photos WebAPI.

## Install

```bash
go install github.com/s00500/syphocli@latest
```

Or build from a checkout:

```bash
go build -o syphocli .
# optionally: mv syphocli /usr/local/bin/
```

Requires Go 1.24+. Credentials are stored in the OS keyring (macOS Keychain,
Windows Credential Manager, or libsecret on Linux) via
[go-keyring](https://github.com/zalando/go-keyring), with a local file fallback
for headless machines — see [Credential storage](#credential-storage).

## Getting started

```bash
syphocli login --server https://photos.example.com --user YOUR_ACCOUNT
# prompts for your password (hidden), then stores it + the session in the OS keyring
syphocli whoami
```

The server URL, account, and default space are saved to
`~/Library/Application Support/syphocli/config.yaml`. Your **password and session token
never touch that file** — they live in the OS keyring (macOS Keychain, Windows
Credential Manager, or libsecret on Linux) under the service `syphocli`.
Sessions are refreshed automatically from the stored password when they expire.

## Credential storage

On first use syphocli probes the OS keyring and uses it when it answers. Headless
Linux machines (a Raspberry Pi over SSH, a container, a systemd unit) typically have
no Secret Service provider on the session bus, which otherwise fails with:

```
The name org.freedesktop.secrets was not provided by any .service files
```

There syphocli falls back to `credentials.json` next to `config.yaml`
(`~/.config/syphocli/` on Linux), written with mode `0600`. That file holds the
password and session **unencrypted**, protected only by file permissions.

Pin the choice with `SYPHOCLI_SECRET_STORE`:

```bash
SYPHOCLI_SECRET_STORE=file     syphocli login ...   # always use the local file
SYPHOCLI_SECRET_STORE=keyring  syphocli login ...   # always use the OS keyring (fail if absent)
```

To use a real keyring on a headless Linux box instead, install one and give the
process a session bus:

```bash
sudo apt install gnome-keyring libsecret-1-0
dbus-run-session -- sh -c 'echo "$LOGIN_PASSWORD" | gnome-keyring-daemon --unlock; syphocli whoami'
```

## Spaces

Every command works against either your **personal** library (`SYNO.Foto.*`) or the
NAS-wide **shared/team** space (`SYNO.FotoTeam.*`):

```bash
syphocli album list                 # personal (default)
syphocli album list --space shared  # shared/team space
```

Set a different default with `default_space: shared` in the config file.

## Commands

```bash
# Upload
syphocli upload IMG_0001.jpg IMG_0002.jpg
syphocli upload ~/Pictures/trip --recursive --folder /2026/trip
syphocli upload *.jpg --album "Summer 2026" --create-album --duplicate rename

# Verify a local folder against a remote folder (remote is searched recursively)
syphocli check ~/Pictures/trip --folder /2026/trip
syphocli check ~/Pictures/trip --folder /2026/trip --quiet

# Items
syphocli item delete --id 101 --yes

# Albums
syphocli album list [--json]
syphocli album info "Summer 2026"        # or --id 42
syphocli album create "Summer 2026" --from-folder /2026/trip
syphocli album rename "Summer 2026" "Summer Holiday"
syphocli album add "Summer 2026" --item-id 101 --item-id 102
syphocli album delete "Summer 2026" --yes

# Share links
syphocli share create "Summer 2026"                 # prints the public URL
syphocli share create "Summer 2026" --password s3cret --expire 0
syphocli share list
syphocli share info "Summer 2026"
syphocli share update "Summer 2026" --password newpw
syphocli share revoke "Summer 2026" --yes
```

Album/share commands accept a human-readable album **name** (resolved via the album
list; ambiguous names error) or an explicit `--id`.

Add `--json` to most read commands for machine-readable output.

## Configuration reference

`~/Library/Application Support/syphocli/config.yaml`:

```yaml
server: https://photos.example.com
user: your_account
default_space: personal   # or: shared
# webapi_root: /webapi/    # override only if your NAS serves the API elsewhere
                           # (e.g. /photo/webapi/ when accessed at the NAS root)
```

## Notes / limitations

- **`--folder` organizes by date.** Synology's upload API only accepts a folder *path*
  and files photos into `<folder>/YYYY/MM` under it (there is no "drop directly in this
  folder" upload). Without `--folder`, items go to your library's default location. In
  both cases the item ids are captured, so `--album` still puts exactly the uploaded
  photos into the album regardless of where they physically land.
- **Albums are personal-space only.** The shared/team space has no album API, so
  `album`/`share` commands always operate on your personal space (a note is printed if
  you pass `--space shared`). `upload` does support `--space shared`.
- **2FA:** the `--otp CODE` flag is wired through, but the tool does not generate TOTP
  codes itself.
- **Share URL** is `<server>/mo/sharing/<passphrase>` (verified against this instance);
  it is derived from the WebAPI root, so a NAS-at-root install yields `/photo/mo/sharing/`.
- Reverse-engineered API: behavior varies between DSM/Photos builds. The client
  auto-resolves API paths and versions via `SYNO.API.Info`, so it adapts to your build.
- Download/export and conditional (smart) albums are out of scope for v1.
```

## License

[MIT](LICENSE) © 2026 Lukas Bachschwell
