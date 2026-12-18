<div align="center">

# 🧰 toolbox

**Find, install, and remove command-line tools from one terminal.**

![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-007D9C?style=flat-square&logo=go&logoColor=white)
![Platform macOS and Linux](https://img.shields.io/badge/platform-macOS%20%7C%20Linux-334155?style=flat-square)
![SQLite](https://img.shields.io/badge/registry-SQLite-0F766E?style=flat-square&logo=sqlite)

[Installation](#installation) · [Quick start](#quick-start) · [Package sources](#package-sources) · [Removal](#removal) · [Development](#development)

</div>

`toolbox` searches PyPI and detected package managers (Homebrew, PDTM, APT, DNF, and Pacman) in parallel, then shows you which sources offer the tool you want. It also manages standalone executables you already have on disk. A local SQLite registry keeps track of what you installed and where it came from.

When a command belongs to a larger package, `toolbox remove` shows you the package it would remove before asking for confirmation.

## Installation

Install or upgrade toolbox on macOS or Linux (arm64 or amd64). The binary itself needs neither Go nor administrator privileges.

```sh
curl -fsSL https://github.com/Bafomet111/toolbox/releases/latest/download/install.sh | sh
```

The installer selects the [latest release](https://github.com/Bafomet111/toolbox/releases/latest) for your system, checks the archive's SHA-256 checksum, and runs `--help` before replacing `~/.local/bin/toolbox`. The command above requires `curl` to start. The installer checks for `tar`, `gzip`, and either `sha256sum` or `shasum`. On Linux it can offer to install missing tools or the SQLite runtime through APT, DNF, or Pacman.

On first install, toolbox shows the detected managers and asks about each missing optional component. Press Enter to skip one. Without a terminal, it only reports optional dependencies. Upgrades skip this step.

To choose a mode, replace `| sh` in the command above with one of the following options.

- `| sh -s -- --minimal` installs only toolbox and reports missing requirements without installing them.
- `| sh -s -- --full` requests all missing components without toolbox prompts, including Homebrew, Python and PDTM. System changes may require sudo. If an optional installation fails, the toolbox binary remains installed.

If `~/.local/bin` is missing from your PATH, add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile. To launch local copies and PyPI commands by name, also add `export PATH="$HOME/.toolbox/bin:$PATH"`. Open a new terminal after editing the profile.

### Updating toolbox

```sh
toolbox version                # Show version, platform and UTC build time
toolbox self-update --dry-run  # Check the latest release without downloading the archive
toolbox self-update            # Confirm before replacing the running executable
```

Use `--yes` to skip confirmation in scripts. Toolbox checks for a newer release only when you run `self-update`. It verifies the archive against the release's SHA-256 checksum, runs the new binary with `--version`, then atomically replaces the executable. The registry and installed tools stay untouched. Use `toolbox update` for managed packages.

Source builds and workflow builds without a release version report `dev` and skip self-updates. If your copy predates `self-update`, run the installation command above once to switch to a release that supports it.

### Optional components

Run `toolbox setup` to repeat the interactive check. Use `toolbox setup --full --dry-run` to preview all commands or select one component.

| Command | What it sets up |
| --- | --- |
| `toolbox setup --brew` | [Homebrew](https://brew.sh/) through its official installer |
| `toolbox setup --pip` | Python 3.8+, pip and venv for isolated PyPI installations |
| `toolbox setup --pdtm` | [PDTM](https://github.com/projectdiscovery/pdtm) in `~/go/bin` via `go install`, including Go if missing |

Setup uses a detected Linux package manager or Homebrew for Python and Go. It skips components already present. Add `--yes` to approve the selected setup. Interactive package installs can also offer to set up a missing manager. In scripts, run setup separately before `toolbox install --yes`.

> [!NOTE]
> The CLI currently displays help and prompts in Russian. At confirmation prompts, enter `y` or `да` to proceed. Press Enter to cancel.

## Quick start

Search for `jq`, preview the available sources, then choose one to install.

```sh
toolbox search jq
toolbox install jq --dry-run
toolbox install jq
```

Inspect the installed package and review your changes.

```sh
toolbox info jq
toolbox list
toolbox history
```

If several packages match, choose one from the numbered list. If a catalog lookup fails, specify a source explicitly to continue.

## Package sources

| Source | Example | What happens |
| --- | --- | --- |
| APT (Debian, Ubuntu, Kali) | `toolbox install --apt jq` | Installs through apt-get |
| DNF (Fedora) | `toolbox install --dnf jq` | Uses DNF with repoquery and RPM |
| Pacman (Arch Linux) | `toolbox install --pacman jq` | Installs from sync repositories |
| Homebrew formula | `toolbox install --formula ripgrep` | Installs a formula through Homebrew |
| Homebrew cask | `toolbox install --cask firefox` | Installs an application through Homebrew |
| PyPI | `toolbox install --pip black` | Creates a private virtual environment and links its commands into `~/.toolbox/bin` |
| PDTM | `toolbox install --pdtm httpx` | Delegates installation to ProjectDiscovery Tool Manager |
| Local executable | `toolbox install ./demo --name my-demo` | Copies the executable and records its SHA-256 checksum |

Use `--brew` to consider both formulas and casks. To narrow a Homebrew search to a GitHub or GitLab repository owner, run `toolbox install jq --owner jqlang`. PyPI searches require an exact project name.

A path such as `./demo` or an existing file in the current directory selects local installation. Use an explicit source flag when a package and a local file share a name.

### Linux package managers

Run `toolbox doctor` to see which managers are available. Toolbox detects system managers on PATH and also checks `/home/linuxbrew/.linuxbrew/bin/brew` for Homebrew.

Use the same manager flag for search, package details, and installed packages. For example, try `toolbox search --apt jq`, `toolbox info --apt jq`, or `toolbox list --apt`. Use exact package names for installation and removal.

Run toolbox as your regular user. It calls `sudo` for system changes unless already running as root. The manager may also ask for confirmation. Passing `--yes` accepts its transaction, including dependency changes. A dry run previews the command without resolving the full transaction.

APT and Pacman use local repository indexes. Keep them current with your distribution's normal update process. On Arch, use full system upgrades to keep dependencies in sync.

## Maintenance

```sh
toolbox doctor
toolbox outdated
toolbox update --dry-run
toolbox update jq
toolbox update --yes
```

`doctor` checks SQLite, registered files, virtual environments, command links and manager availability. It reports PATH hints and exits with an error for broken registrations. Missing optional managers are fine when no registered packages require them.

`outdated [name]` and `update [name]` use the registry. Omit the name to check all entries. Each update requires confirmation unless you pass `--yes`. A failed check is reported separately and other packages can still update. System packages use their registered manager for version checks and individual updates. Homebrew and PDTM use their own version checks. PDTM may run a registered executable to determine its version. Python updates use pip in the existing environment and refresh command links. External manager changes cannot be rolled back if a later registry or link operation fails.

Local updates copy the original file again if its SHA-256 changes. A modified destination blocks the update. Local installation now asks for confirmation too. Use `--yes` for unattended installs.

Automatic installation shows commands for matching sources. If a catalog fails, select a source explicitly. A preview with `--dry-run` leaves the toolbox registry and managed files unchanged. External tools may still query the network or maintain caches.

## Removal

```sh
toolbox remove jq --dry-run
toolbox remove jq
```

For system packages installed outside toolbox, specify the manager explicitly, for example `toolbox remove --apt jq --dry-run`. Registered packages use their saved manager.

Toolbox checks its registry, installed Homebrew packages, and the PDTM directory. It can also look up a Python project by a command it provides. If several installations match, select one or narrow the search with `--formula`, `--cask`, `--brew`, `--pip`, `--pdtm`, or `--local`.

> [!WARNING]
> Review the package name before confirming. For example, if Homebrew provides `npm` through `node`, removing `npm` can remove the entire `node` formula. Removing a managed Python project deletes its whole virtual environment, including any files you added to it.

- Homebrew and PDTM can remove installations made outside toolbox. If a manager check fails, narrow the search to a working source. When PDTM confirms a registered file is absent, `remove --pdtm` offers to remove only its registration.
- Python removal is limited to environments registered by toolbox.
- Local removal checks the managed copy against its recorded checksum. It refuses to delete modified files or replacement symlinks and leaves the original source file alone.

Use `--dry-run` to preview an operation. For scripts, `--yes` skips confirmation. It does not resolve ambiguous matches.

## More commands

| Command | Purpose |
| --- | --- |
| `toolbox list [query]` | Filter registered tools by name |
| `toolbox list --brew` | Show installed Homebrew packages and versions |
| `toolbox list --pdtm` | List executables in the PDTM directory |
| `toolbox pdtm` | Show the PDTM version and binary directory |
| `toolbox discover` | List executables on your PATH without registering them |
| `toolbox history` | Review recorded installations and removals |

<details>
<summary><strong>Where toolbox stores its data</strong></summary>

```text
~/.toolbox/
├── bin/        Local copies and Python command links
├── venvs/      One virtual environment per Python project
├── locks/      Per-project locks for concurrent operations
└── state.db    SQLite registry, package sources, checksums, and history
```

Homebrew and PDTM keep their own installation directories.

</details>

## Development

Building from source requires Go 1.23+, a C compiler and SQLite development headers for cgo. On macOS, run `xcode-select --install`. On Debian or Ubuntu, install `build-essential` and `libsqlite3-dev` alongside Go. Run these checks from the repository root.

```sh
go vet ./...
go test -race ./...
go build -o dist/toolbox .
./dist/toolbox --help
```

### Manual builds and releases

Open [Actions → Build toolbox](../../actions/workflows/build.yml), click **Run workflow**, and select a branch. Pushes, tags, and pull requests do not start builds.

- Leave **Release version** blank to test and build all four platforms. Download the archives from the workflow run.
- Enter a version such as `v1.0.0` to also publish the archives, `SHA256SUMS`, and `install.sh` to GitHub Releases after all checks pass. The workflow creates the tag on the selected commit if needed.
