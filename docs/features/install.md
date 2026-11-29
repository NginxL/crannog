# Install

- **Status:** Implemented
- **Use cases:** [autonomous-agent](../use-cases/autonomous-agent.md)
- **Decisions:** [0006](../decisions/0006-repository-layout.md), [0030](../decisions/0030-seatbelt.md)

## Summary

`install.sh` installs or updates crannog: the binaries, their symlinks in
`/usr/local/bin`, and what crannog cannot set up itself in Seatbelt.

## Usage

```sh
curl -fsSL https://raw.githubusercontent.com/hettiger/crannog/main/install.sh | bash
```

## Behavior

1. Fails unless it runs on macOS on Apple Silicon with `go` in `PATH`.
2. Runs `go install github.com/hettiger/crannog/...@latest`. The binaries
   land in `GOBIN`, or `bin` of the first `GOPATH` entry; neither has to be
   in `PATH`.
3. Links `crannog` and `git-remote-crannog` into `/usr/local/bin`, so that
   git clients without the shell's `PATH` (GUI apps) find the helper:
   - a link that already points to the installed binary stays;
   - a symlink to a binary of the same name elsewhere is replaced;
   - any other file there stops the script with a message.

   Without `sudo` if `/usr/local/bin` exists and is writable. Otherwise it
   asks on the terminal whether to use `sudo` for the links (and for
   creating `/usr/local/bin`); declined, or without a terminal, it prints
   the commands instead.
4. Adds the generic password "crannog keychain" (account `crannog`) with a
   random value to the login keychain, unless it exists: the password of
   crannog's own keychain for secrets. Seatbelt leaves the login keychain
   read-only for crannog. The value goes through the stdin of
   `security -i`, never through arguments.

Everything runs from one function at the end of the script, so a partly
downloaded script does nothing. Running it again updates crannog.
