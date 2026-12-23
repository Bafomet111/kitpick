<div align="center">

# 🧰 Kitpick

**Find, install, and remove command-line tools from one terminal.**

[![Homebrew tap](https://img.shields.io/badge/Homebrew-bafomet111%2Ftap-FBB040?style=flat-square&logo=homebrew&logoColor=white)](https://github.com/Bafomet111/homebrew-tap)
[![GitHub release asset downloads](https://img.shields.io/github/downloads/Bafomet111/kitpick/total?style=flat-square&logo=github&label=asset%20downloads&color=2563EB)](https://github.com/Bafomet111/kitpick/releases "Downloads of binary archives, installers and checksum files across all releases")
![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-007D9C?style=flat-square&logo=go&logoColor=white)
![Platform macOS and Linux](https://img.shields.io/badge/platform-macOS%20%7C%20Linux-334155?style=flat-square)
![SQLite](https://img.shields.io/badge/registry-SQLite-0F766E?style=flat-square&logo=sqlite)

[Installation](#installation) · [Interactive menu](#interactive-menu) · [Quick start](#quick-start) · [Package sources](#package-sources) · [Removal](#removal) · [Development](#development)

</div>

`kitpick` searches PyPI and detected package managers (Homebrew, PDTM, APT, DNF, and Pacman) in parallel, then shows you which sources offer the tool you want. It also manages standalone executables you already have on disk. A local SQLite registry keeps track of what you installed and where it came from.

When a command belongs to a larger package, `kitpick remove` shows you the package it would remove before asking for confirmation.

![Kitpick TUI demo with sample data showing package filtering and installation history](docs/kitpick-tui.gif)

## Installation

Choose one installation method for macOS or Linux (arm64 or amd64). Homebrew, APT and the shell installer use prebuilt binaries. Go builds Kitpick from source.

### Homebrew

```sh
brew install bafomet111/tap/kitpick
```

Run `kitpick tui` to open the menu or `kitpick setup` to configure optional tools. To upgrade, run `brew update && brew upgrade kitpick`. If you previously used the shell installer, check `type -a kitpick` to see which copy your shell runs.

### Go install

Requires Go 1.23+, a C compiler and SQLite development headers for cgo. On macOS, install the Command Line Tools with `xcode-select --install`. On Debian or Ubuntu, install `build-essential` and `libsqlite3-dev` alongside Go.

```sh
go install github.com/Bafomet111/kitpick@latest
kitpick --version
```

Add the directory printed by `go env GOBIN` to your PATH. If it is empty, use `$(go env GOPATH)/bin` (usually `~/go/bin`). Run `kitpick self-update` to repeat the Go installation in the current executable’s directory. Use `--dry-run` to preview the command or `--yes` to skip confirmation. This requires the same build tools as installation. Go builds show `unknown` for the build time. For older versions that report `dev`, repeat the install command once after the new release.

### APT

Available after the first signed release for Linux amd64 and arm64. Follow the [repository setup instructions](docs/apt.ru.md#install) once, then use `sudo apt update && sudo apt install kitpick`. Upgrade with `sudo apt update && sudo apt install --only-upgrade kitpick`. APT manages the binary in `/usr/bin`. Check `type -a kitpick` if you previously used another installer.

### Shell installer

```sh
curl -fsSL https://github.com/Bafomet111/kitpick/releases/latest/download/install.sh | sh
```

The installer selects the [latest release](https://github.com/Bafomet111/kitpick/releases/latest) for your system, checks the archive's SHA-256 checksum, and runs `--help` before replacing `~/.local/bin/kitpick`. The command above requires `curl` to start. The installer checks for `tar`, `gzip`, and either `sha256sum` or `shasum`. On Linux it can offer to install missing tools or the SQLite runtime through APT, DNF, or Pacman.

On first install, Kitpick shows the detected managers and asks about each missing optional component. Press Enter to skip one. Without a terminal, it only reports optional dependencies. Upgrades skip this step.

To choose a mode, replace `| sh` in the command above with one of the following options.

- `| sh -s -- --minimal` installs only kitpick and reports missing requirements without installing them.
- `| sh -s -- --full` requests all missing components without kitpick prompts, including Homebrew, Python and PDTM. System changes may require sudo. If an optional installation fails, the kitpick binary remains installed.

If `~/.local/bin` is missing from your PATH, add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile. To launch local copies and PyPI commands by name, also add `export PATH="$HOME/.kitpick/bin:$PATH"`. Open a new terminal after editing the profile.

### Updating a shell installation

```sh
kitpick version                # Show version, platform and UTC build time
kitpick self-update --dry-run  # Check the latest release without downloading the archive
kitpick self-update            # Confirm before replacing the running executable
```

Use `--yes` to skip confirmation in scripts. Kitpick checks for a newer release only when you run `self-update`. It verifies the archive against the release's SHA-256 checksum, runs the new binary with `--version`, then atomically replaces the executable. The registry and installed tools stay untouched. Use `kitpick update` for managed packages.

Local checkout builds and workflow builds without a release version report `dev` and skip self-updates. If your copy predates `self-update`, run the installation command above once to switch to a release that supports it.

### Optional components

Run `kitpick setup` to repeat the interactive check. Use `kitpick setup --full --dry-run` to preview all commands or select one component.

| Command | What it sets up |
| --- | --- |
| `kitpick setup --brew` | [Homebrew](https://brew.sh/) through its official installer |
| `kitpick setup --pip` | Python 3.8+, pip and venv for isolated PyPI installations |
| `kitpick setup --pdtm` | [PDTM](https://github.com/projectdiscovery/pdtm) in `~/go/bin` via `go install`, including Go if missing |

Setup uses a detected Linux package manager or Homebrew for Python and Go. It skips components already present. Add `--yes` to approve the selected setup. Interactive package installs can also offer to set up a missing manager. In scripts, run setup separately before `kitpick install --yes`.

## Language

Kitpick uses Russian for Russian locales and English otherwise. It checks the first non-empty value of `LC_ALL`, `LC_MESSAGES`, and `LANG`, in that order. Override the language for one command with `--lang en` or `--lang ru`.

```sh
kitpick --lang en tui
kitpick list --lang ru
```

At confirmation prompts, enter `y` or `да` to proceed. Press Enter to cancel. Package descriptions and output from external tools retain their original language.

## Interactive menu

Run `kitpick` without arguments to print help. Open the interactive menu explicitly in a terminal.

```sh
kitpick tui               # Packages registered with kitpick
kitpick tui search        # Start typing a query
kitpick tui search redis  # Search immediately
kitpick tui updates       # Check for package updates
kitpick tui history       # Review past operations
```

Use **Tab** or **← →** to switch tabs and **↑ ↓** or **PgUp/PgDn** to select a row.

| Tab | Actions |
| --- | --- |
| Пакеты (Packages) | **Enter** for details, **u** to update, **d** to remove |
| Поиск (Search) | Type a query and press **Enter**, then **i** to install from the selected source or **Enter** for details |
| Обновления (Updates) | Check managed packages for updates and press **u** to update the selected one |
| История (History) | Browse recorded actions, newest first |

Press **/** to edit the search query or filter the current list. **Enter** applies the input and **Esc** cancels editing or clears a filter. Outside the input field, **r** reloads the tab, **D** runs diagnostics, **S** opens setup and **q** quits. **Ctrl+C** exits the menu at any time.

Package actions use the usual CLI prompts. Press Enter after the command finishes to return to the menu. For scripts, use explicit commands such as `kitpick list`.

## Quick start

Search for `jq`, preview the available sources, then choose one to install.

```sh
kitpick search jq
kitpick install jq --dry-run
kitpick install jq
```

Inspect the installed package and review your changes.

```sh
kitpick info jq
kitpick list
kitpick history
```

If several packages match, choose one from the numbered list. If a catalog lookup fails, specify a source explicitly to continue.

## Package sources

| Source | Example | What happens |
| --- | --- | --- |
| APT (Debian, Ubuntu, Kali) | `kitpick install --apt jq` | Installs through apt-get |
| DNF (Fedora) | `kitpick install --dnf jq` | Uses DNF with repoquery and RPM |
| Pacman (Arch Linux) | `kitpick install --pacman jq` | Installs from sync repositories |
| Homebrew formula | `kitpick install --formula ripgrep` | Installs a formula through Homebrew |
| Homebrew cask | `kitpick install --cask firefox` | Installs an application through Homebrew |
| PyPI | `kitpick install --pip black` | Creates a private virtual environment and links its commands into `~/.kitpick/bin` |
| PDTM | `kitpick install --pdtm httpx` | Delegates installation to ProjectDiscovery Tool Manager |
| Local executable | `kitpick install ./demo --name my-demo` | Copies the executable and records its SHA-256 checksum |

Use `--brew` to consider both formulas and casks. To narrow a Homebrew search to a GitHub or GitLab repository owner, run `kitpick install jq --owner jqlang`. PyPI searches require an exact project name.

A path such as `./demo` or an existing file in the current directory selects local installation. Use an explicit source flag when a package and a local file share a name.

### Linux package managers

Run `kitpick doctor` to see which managers are available. Kitpick detects system managers on PATH and also checks `/home/linuxbrew/.linuxbrew/bin/brew` for Homebrew.

Use the same manager flag for search, package details, and installed packages. For example, try `kitpick search --apt jq`, `kitpick info --apt jq`, or `kitpick list --apt`. Use exact package names for installation and removal.

Run kitpick as your regular user. It calls `sudo` for system changes unless already running as root. The manager may also ask for confirmation. Passing `--yes` accepts its transaction, including dependency changes. A dry run previews the command without resolving the full transaction.

APT and Pacman use local repository indexes. Keep them current with your distribution's normal update process. On Arch, use full system upgrades to keep dependencies in sync.

## Maintenance

```sh
kitpick doctor
kitpick outdated
kitpick update --dry-run
kitpick update jq
kitpick update --yes
```

`doctor` checks SQLite, registered files, virtual environments, command links and manager availability. It reports PATH hints and exits with an error for broken registrations. Missing optional managers are fine when no registered packages require them.

`outdated [name]` and `update [name]` use the registry. Omit the name to check all entries. Each update requires confirmation unless you pass `--yes`. A failed check is reported separately and other packages can still update. System packages use their registered manager for version checks and individual updates. Homebrew and PDTM use their own version checks. PDTM may run a registered executable to determine its version. Python updates use pip in the existing environment and refresh command links. External manager changes cannot be rolled back if a later registry or link operation fails.

Local updates copy the original file again if its SHA-256 changes. A modified destination blocks the update. Local installation now asks for confirmation too. Use `--yes` for unattended installs.

Automatic installation shows commands for matching sources. If a catalog fails, select a source explicitly. A preview with `--dry-run` leaves the kitpick registry and managed files unchanged. External tools may still query the network or maintain caches.

## Removal

```sh
kitpick remove jq --dry-run
kitpick remove jq
```

For system packages installed outside kitpick, specify the manager explicitly, for example `kitpick remove --apt jq --dry-run`. Registered packages use their saved manager.

Kitpick checks its registry, installed Homebrew packages, and the PDTM directory. It can also look up a Python project by a command it provides. If several installations match, select one or narrow the search with `--formula`, `--cask`, `--brew`, `--pip`, `--pdtm`, or `--local`.

> [!WARNING]
> Review the package name before confirming. For example, if Homebrew provides `npm` through `node`, removing `npm` can remove the entire `node` formula. Removing a managed Python project deletes its whole virtual environment, including any files you added to it.

- Homebrew and PDTM can remove installations made outside kitpick. If a manager check fails, narrow the search to a working source. When PDTM confirms a registered file is absent, `remove --pdtm` offers to remove only its registration.
- Python removal is limited to environments registered by kitpick.
- Local removal checks the managed copy against its recorded checksum. It refuses to delete modified files or replacement symlinks and leaves the original source file alone.

Use `--dry-run` to preview an operation. For scripts, `--yes` skips confirmation. It does not resolve ambiguous matches.

## More commands

| Command | Purpose |
| --- | --- |
| `kitpick list [query]` | Filter registered tools by name |
| `kitpick list --brew` | Show installed Homebrew packages and versions |
| `kitpick list --pdtm` | List executables in the PDTM directory |
| `kitpick pdtm` | Show the PDTM version and binary directory |
| `kitpick discover` | List executables on your PATH without registering them |
| `kitpick history` | Review recorded installations and removals |

<details>
<summary><strong>Where Kitpick stores its data</strong></summary>

```text
~/.kitpick/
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
go build -o dist/kitpick .
./dist/kitpick --help
```

### Manual builds and releases

Open [Actions → Build kitpick](../../actions/workflows/build.yml), click **Run workflow**, and select a branch. Pushes, tags, and pull requests do not start builds.

- Leave **Release version** blank to test and build all four platforms. Download the archives from the workflow run.
- Enter a version such as `v1.2.1` to also publish the archives, `SHA256SUMS`, and `install.sh` to GitHub Releases after all checks pass. The workflow creates the tag on the selected commit if needed.

Releases from `main` also update the [Homebrew formula](https://github.com/Bafomet111/homebrew-tap/blob/main/Formula/kitpick.rb) using the published checksums. The `homebrew` job uses the `HOMEBREW_TAP_TOKEN` repository secret with Contents read/write access to the tap.
