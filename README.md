# syphocli

A command-line client for **Synology Photos**: upload photos/videos, manage albums
(list, create, rename, delete, inspect), and control public share links — all from the
terminal. Talks directly to the (undocumented) Synology Photos WebAPI.

## Install

```bash
go build -o syphocli .
# optionally: mv syphocli /usr/local/bin/
```

Requires Go 1.24+ and macOS (credentials are stored in the login Keychain via the
`security` CLI).

## Getting started

```bash
syphocli login --server https://photos.bachi.io --user YOUR_ACCOUNT
# prompts for your password (hidden), then stores it + the session in the Keychain
syphocli whoami
```

The server URL, account, and default space are saved to
`~/Library/Application Support/syphocli/config.yaml`. Your **password and session token
never touch that file** — they live in the macOS Keychain under the service `syphocli`.
Sessions are refreshed automatically from the stored password when they expire.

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
server: https://photos.bachi.io
user: your_account
default_space: personal   # or: shared
# webapi_root: /webapi/    # override only if your NAS serves the API elsewhere
                           # (e.g. /photo/webapi/ when accessed at the NAS root)
```

## Notes / limitations

- **2FA:** the `--otp CODE` flag is wired through for a one-time code, but the tool does
  not generate TOTP codes itself.
- **Share URL:** links are composed as `<server>/mo/sharing/<passphrase>`. If your
  instance serves the sharing UI under a different path, adjust as needed.
- Reverse-engineered API: behavior can vary between DSM/Photos builds. The client
  auto-resolves API paths and versions via `SYNO.API.Info`, so it adapts to your build.
- Download/export and conditional (smart) albums are out of scope for v1.
```
