# Spike: proxy secrets

Checks how crannog can keep secrets for the proxy off the host's disk: in a
keychain of crannog's own in `~/.crannog`, managed through
`/usr/bin/security` only, and as plaintext only in a tmpfs in the proxy
container. It runs in Seatbelt with `spike.sb`, the rules of crannog's
profile ([ADR 0030](../../decisions/0030-seatbelt.md)) for the places it
needs, so the login keychain is read-only. `setup.sh` is the step outside
Seatbelt an installation would do: it keeps the keychain's password in the
login keychain. Rerun it after updating Apple Containers or iron-proxy.

## What it checks

1. **Proxy:** a tmpfs on `/etc/iron-proxy/secrets` under the read-only mount
   of `/etc/iron-proxy`; a secret written through `container exec` on
   stdin; iron-proxy 0.61.0 swapping a placeholder for it; `require_tls`
   keeping it off plain HTTP; rotation by rewriting and reloading; an empty
   tmpfs after a restart; no copy in the host's directories.
2. **Keychain, in Seatbelt:** whether writing to the login keychain fails;
   reading the password from it; a keychain of its own in `~/.crannog`
   created with that password, outside the user's search list; passwords
   and values on the stdin of `security -i`, never in arguments; values
   with quotes, spaces and umlauts; replacing a value; items not found
   through the search list; listing services and accounts without values;
   deleting all items of a repository id; a silent unlock after a lock.
3. **After a reboot** (`--after-reboot`): the silent unlock again.

It asks at the end whether a macOS dialog appeared: no dialog is part of
the result.

## Running

Requires Apple Silicon, macOS 26, the `container` CLI, an existing
`~/.crannog` and internet access (`postman-echo.com` echoes the request
headers).

```bash
./setup.sh add          # outside Seatbelt: the login item
sandbox-exec -f spike.sb \
  -D CRANNOG_HOME="$(realpath ~/.crannog)" \
  -D TEMP_DIR="$(realpath "$TMPDIR")" \
  ./spike.sh            # or --keep, then reboot and --after-reboot
./setup.sh remove       # outside Seatbelt: the login item, a kept keychain
```

`spike.sh` refuses to run outside Seatbelt. All names start with
`crannog-spike`; in `~/.crannog` it writes only
`crannog-spike.keychain-db` and removes it again. The values are random
test values.

## Result

2026-11-29, `container` 1.7.1, macOS 27.2.1, iron-proxy 0.61.0:
**47 passed, 0 failed**, no dialog.

- `container run --tmpfs` works under a read-only bind mount; the
  proxy's secrets are `root` with mode 600 in the tmpfs, nothing reaches
  the host. `require_tls` keeps the secret off plain HTTP.
- In Seatbelt, writing to the login keychain fails, reading from it works
  without a dialog. The item has to be created outside Seatbelt.
- A keychain created in Seatbelt stays out of the search list: its default
  settings lock it after 300 s and on sleep; `set-keychain-settings`
  without options turns both off.
- `security -w` prints a value with bytes that are not printable (an
  umlaut) as bare hex, which cannot be told from a value that is hex
  itself. `-g` prints `password: "<text>"` or `password: 0x<hex>  "..."`,
  which can.
- Bash in Seatbelt cannot write the temporary file of a heredoc.

Not run yet: `--after-reboot`.

A later probe by hand, outside Seatbelt, with a keychain in `$TMPDIR`:

- `security -i` prints nothing on success; a failed command prints its
  error, and `security -i` exits with its status (51 for a wrong
  password).
- It reads a line of at most 4095 bytes, its newline included, and runs
  the rest as a further command. A line of 4094 characters works; one of
  4097 lost the keychain path's last character and ran `b"` as an
  unknown command; afterwards the login keychain held a probe item.
- In a double-quoted word, `\"` and `\\` stand for `"` and `\`; `'`, `#`
  and umlauts pass as they are.
- `-g` prints a value with `"` as text, one with `\` as hex.
