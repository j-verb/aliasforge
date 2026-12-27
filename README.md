# AliasForge v0.1.0

A Linux terminal utility for creating and managing Bash aliases. No need to
manually edit `~/.bashrc` every time you want a shortcut.

## Quick start

Clone the repository and install locally (Linux, Bash, Git, and Go 1.22+):

```bash
git clone https://github.com/j-verb/aliasforge.git
cd aliasforge
./install.sh
export PATH="$HOME/.local/bin:$PATH"
aliasforge init
aliasforge
```

The installer compiles from source using **Go 1.22 or newer** and downloads
Go module dependencies when needed. If an offline source bundle contains a
vendored copy of the dependencies, the installer uses those instead.

For an Intel/AMD x86-64 Linux binary downloaded from a trusted project build,
place it at `bin/aliasforge-linux-amd64` and run `./install.sh --binary`.
Other architectures should build from source. Neither installation method
requires sudo.

The installer does not edit shell startup files. `aliasforge init` explicitly
enables Bash integration, backing up the existing `~/.bashrc` before adding
the one marked startup block. It is safe to run more than once. To replace an
existing installation intentionally, pass `--force` to the installer.

If the shell cannot find the program, always use `~/.local/bin/aliasforge`.
Paths to executables in your current terminal may need to be refreshed by
logging out and back in, depending on your distribution's PATH configuration.

## Interactive builder

Run `aliasforge` and select a numbered action:

```text
=== AliasForge 0.1.0 ===
Bash alias manager | Ctrl+C cancels a prompt; Ctrl+D exits.

  1) Create alias       5) Search aliases
  2) List aliases       6) Backup aliases
  3) Edit / rename      7) Restore backup
  4) Delete alias       8) Enable Bash integration
  9) Status            10) Import alias export
  0) Exit
```

For a directory alias:

1. Choose **1** and enter the name `projects`.
2. At the command prompt, type `cd ~/Pro`, then press **Tab**.
3. Choose or complete the actual directory name. Press Tab twice to display
   several possible matches if they share a prefix.
4. Press Enter to preview the generated alias. Enter `y` to save it.

At a command prompt, Tab suggests executables found in your PATH, common Bash
builtins, and your managed alias names. For example, typing `neo` followed by
Tab may complete `neovim` if that is an actual executable on your system.
Files and directories are suggested in argument positions; `cd` and `pushd`
suggest only directories. Paths containing spaces are escaped for Bash.
Use the arrow keys, Home/End, Backspace or Ctrl+U to edit the command.
Tab also completes managed alias names in edit/delete prompts.

The program never invokes your alias command during creation or completion.
Review what you enter and execute only commands you trust.

## Command-line operations

The interactive menu is optional. Every main operation can be scripted:

```bash
aliasforge add ll 'ls -lah'
aliasforge add projects 'cd ~/Projects'
aliasforge edit ll 'ls -alh --color=auto'
aliasforge rename projects proj
aliasforge search ls
aliasforge list
aliasforge delete ll
aliasforge backup
aliasforge restore /path/to/aliases-YYYYMMDD-HHMMSS-12345.bak
aliasforge status
aliasforge complete 'cd ~/Pro'
aliasforge --help
```

Pass the **entire command** as one quoted argument to keep Bash from expanding
variables or running pipes/commands before AliasForge receives it. For complex
quoting, use the interactive builder instead.

### Activate changes

New and edited aliases can be loaded in your current Bash shell:

```bash
source ~/.config/aliasforge/aliases.bash
```

Or simply open a new Bash terminal. A running program cannot directly modify
its parent shell. **Deleting, renaming, disabling or restoring aliases may
leave stale aliases in an existing terminal** because sourcing definitions
does not unset old ones. Open a new shell rather than sourcing to clear those
old managed definitions. If a name was also independently defined in your
original shell configuration, that original definition may reappear.

### Existing aliases

AliasForge owns only its own managed file, not manually authored aliases.
To import aliases already loaded in a Bash terminal:

```bash
alias -p > ~/aliases-export.bash
aliasforge import ~/aliases-export.bash
```

The importer accepts the literal output format of Bash's `alias -p` and
does not execute the file. Identical managed aliases are skipped; conflicts
cancel the import rather than overwriting anything. Imported aliases are now
managed by AliasForge, but the original definitions in your startup files are
not removed.

## Files and safety

- `~/.config/aliasforge/aliases.bash`: private, generated Bash definitions.
- `~/.config/aliasforge/backups/`: timestamped alias snapshots and original
  Bash startup backups.
- `~/.bashrc`: a single marked hook is appended by the explicit init command.
  Existing contents and ordinary permissions are preserved.
- No root privileges, no network requests at runtime, and no execution of alias
  commands while building aliases.
- Alias names are validated; duplicate managed aliases are rejected.
- Literal commands are safely single-quoted in the generated Bash file.
- File changes are serialized with a lock and written by atomic rename.
- Unrecognized edits in the managed file are rejected instead of overwritten.
- Symlinks at the actual alias file and .bashrc path are refused rather than
  replaced. If your .bashrc is symlinked, run without integration and source the
  managed file manually or manage the hook yourself.
- Restoring a backup first snapshots the current managed aliases.

Managed definitions are loaded after the previous Bash startup content; a
managed alias with the same name as a prior alias takes precedence. AliasForge
cannot inspect the parent shell's live aliases automatically. The import feature
and your normal Bash `alias` command can help identify conflicts.

To remove integration, leaving the alias data and snapshots intact:

```bash
aliasforge disable
```

To uninstall the CLI, remove `~/.local/bin/aliasforge` after disabling it.
Do not remove the configuration directory unless you also want to lose your
managed aliases and backups.

## Source layout

```text
aliasforge/
├── main.go
├── go.mod / go.sum
├── internal/
│   ├── app/         CLI and interactive prompts
│   ├── completion/  PATH and filesystem completion
│   └── store/       Alias persistence, validation and Bash integration
├── scripts/        Optional interactive smoke test
├── install.sh
└── README.md
```

### Build and verify

```bash
go test -race ./...
go vet ./...
go build -mod=readonly -buildvcs=false -o aliasforge .
# Optional real-terminal smoke test; needs Python 3 and pexpect:
python3 scripts/smoke_test.py ./aliasforge
```

Test suite covers alias CRUD, Bash quoting and nonexecution during sourcing,
validation, backups, import, corruption detection, startup hook idempotence,
symlink refusal, concurrent writes, and completion. The smoke test drives the
actual interactive UI through a pseudo-terminal, creates aliases with Tab,
edits one, sources and runs the resulting aliases, then backs up, restores,
and disables integration. It uses a temporary home directory, not your home.

### Version 0.1 scope

Bash on Linux only. The interactive interface uses an editable numbered menu,
rather than a full-screen GUI. Completion is basic and does not execute a
shell parser: complex expansions, command-specific flags, shell functions,
and arbitrary shell grammar are not supported by the completion engine.
It follows the current working directory for relative paths; use absolute
paths or `~/` if the shortcut should work from anywhere. Fish/Zsh support
and distro packaging are possible future additions.

Third-party Go dependencies retain their respective licenses. No project
license has been selected yet; please contact the repository owner before
redistributing the project.
