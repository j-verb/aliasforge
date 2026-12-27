# AliasForge v0.1.3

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
# Open a new Bash terminal once, then:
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

Run `aliasforge` and select a numbered action. The dashboard shows your
managed alias count and live Bash activation status. A wide terminal
groups the actions into two columns; narrower terminals display one column.

```text
╭──────────────────────────────────────────────────────────────────────────╮
│ AliasForge                                                        v0.1.3 │
│ Bash alias manager                                                       │
├──────────────────────────────────────────────────────────────────────────┤
│ 3 managed aliases                                     Live sync: active  │
├──────────────────────────────────────────────────────────────────────────┤
│ MANAGE ALIASES                      TOOLS                                │
│  1) Create alias                     6) Backup aliases                   │
│  2) List aliases                     7) Restore backup                   │
│  3) Edit / rename                    8) Enable Bash integration          │
│  4) Delete alias                     9) Status                           │
│  5) Search aliases                  10) Import alias export              │
├──────────────────────────────────────────────────────────────────────────┤
│  0) Exit                                                                 │
╰──────────────────────────────────────────────────────────────────────────╯
  Ctrl+C cancel  ·  Ctrl+D exit  ·  q quit
Choose:
```

The interactive menu uses the terminal's color palette, includes alias previews,
and keeps the latest success/error/cancellation feedback visible after the menu redraws. Saves are verified by reading the managed file back. Set `NO_COLOR=1 aliasforge` to
disable color. CLI subcommands remain plain text for scripts and pipes.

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
aliasforge backups
aliasforge restore latest
aliasforge restore /path/to/aliases-YYYYMMDD-HHMMSS-12345.bak
aliasforge status
aliasforge complete 'cd ~/Pro'
aliasforge --help
```

Pass the **entire command** as one quoted argument to keep Bash from expanding
variables or running pipes/commands before AliasForge receives it. For complex
quoting, use the interactive builder instead.

### Automatic alias activation

After the one-time `aliasforge init`, **open a new Bash terminal**. From then on,
run `aliasforge` normally by name. The Bash integration runs the executable and
refreshes the current shell's aliases when the editor exits or an alias-changing
CLI command succeeds. Creates, edits, renames, deletes, imports, and restores
take effect in that terminal without manually sourcing a file. Existing
unrelated Bash aliases are preserved.

Upgrading from an earlier version, or if live activation is not detected:

```bash
git pull --ff-only
./install.sh --force
aliasforge init
```

Open a new Bash terminal once. Recognized older startup hooks and integration
scripts are migrated with backups; saved aliases are not changed.

Check activation by running:

```bash
aliasforge status
type -t aliasforge
```

The status should say `Current shell sync: active` and Bash should report
`function`. If it reports `file` or live sync is not detected, alias data can
still be saved successfully but a Go child process cannot update the parent
shell. Run `aliasforge init` and open a new Bash terminal. A one-time source of
`~/.config/aliasforge/aliases.bash` also makes definitions available in the
current terminal, although it does not establish automatic refresh.

### Backup and restore

Choose **6) Backup aliases** to create a snapshot of your managed aliases.
Then choose **7) Restore backup** to see valid snapshots, newest first, with
dates and alias counts. Select a number to preview its aliases and explicitly
confirm replacement. Use **F** to choose a different file if needed.
Startup and integration backups are not alias snapshots and are excluded.
The current managed file is backed up before restoration, even if it has
become corrupted.

Use `aliasforge backups` to list snapshots from the CLI, or
`aliasforge restore latest` to restore the newest valid snapshot. The restore
command also accepts a snapshot's filename or full path.

If you directly invoke the binary by path or through `command aliasforge`,
you bypass the shell integration. In that situation open a new terminal or
manually source the generated definitions (sourcing alone won't unset old
aliases). Changes made in one Bash terminal do not automatically affect other
already-open terminals. Avoid creating an alias named `aliasforge`, which
would shadow the command. If you already have a shell function named
`aliasforge`, the integration leaves it unchanged.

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
- `~/.config/aliasforge/integration.bash`: the managed Bash wrapper that refreshes live aliases.
- `~/.bashrc`: a single marked hook is appended or upgraded by the explicit init command.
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

Bash 4.2+ on Linux only. The interactive interface uses a responsive, color-styled numbered menu,
rather than a full-screen GUI. Completion is basic and does not execute a
shell parser: complex expansions, command-specific flags, shell functions,
and arbitrary shell grammar are not supported by the completion engine.
It follows the current working directory for relative paths; use absolute
paths or `~/` if the shortcut should work from anywhere. Fish/Zsh support
and distro packaging are possible future additions.

Third-party Go dependencies retain their respective licenses. No project
license has been selected yet; please contact the repository owner before
redistributing the project.
