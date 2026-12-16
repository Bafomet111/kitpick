<div align="center">

# 🧰 toolbox

**Find, install, and remove command-line tools from one terminal.**

![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-007D9C?style=flat-square&logo=go&logoColor=white)
![Platform macOS and Linux](https://img.shields.io/badge/platform-macOS%20%7C%20Linux-334155?style=flat-square)
![SQLite](https://img.shields.io/badge/registry-SQLite-0F766E?style=flat-square&logo=sqlite)

[Installation](#installation) · [Quick start](#quick-start) · [Package sources](#package-sources) · [Removal](#removal) · [Development](#development)

</div>

`toolbox` searches Homebrew, PyPI, and PDTM in parallel, then shows you which sources offer the tool you want. It also manages standalone executables you already have on disk. A local SQLite registry keeps track of what you installed and where it came from.

When a command belongs to a larger package, `toolbox remove` shows you the package it would remove before asking for confirmation.

## Installation

Build from source with Go 1.23+, a C compiler and SQLite development headers. On macOS, install the Xcode Command Line Tools with `xcode-select --install`. On Debian or Ubuntu, install `build-essential` and `libsqlite3-dev` alongside Go.

```sh
git clone https://github.com/Bafomet111/toolbox.git
cd toolbox
mkdir -p "$HOME/.local/bin"
go build -trimpath -o "$HOME/.local/bin/toolbox" .
"$HOME/.local/bin/toolbox" --help
```

If `~/.local/bin` is missing from your PATH, add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile. To launch local copies and PyPI commands by name, also add `export PATH="$HOME/.toolbox/bin:$PATH"`. Open a new terminal after editing the profile.

The binary uses the system SQLite library. Homebrew and PDTM are optional. Only PyPI installations need Python 3.8+ with `venv` and pip.

> [!NOTE]
> The CLI currently displays help and prompts in Russian. At confirmation prompts, enter `y` or `да` to proceed. Press Enter to cancel.

## Quick start

Search for `jq`, preview the Homebrew formula, then install it.

```sh
toolbox search jq
toolbox install --formula jq --dry-run
toolbox install --formula jq
```

Inspect the installed package and review your changes.

```sh
toolbox info jq
toolbox list
toolbox history
```

You can also run `toolbox install jq` to search across sources. If several packages match, choose one from the numbered list. If a catalog lookup fails, specify a source explicitly to continue.

## Package sources

| Source | Example | What happens |
| --- | --- | --- |
| Homebrew formula | `toolbox install --formula ripgrep` | Installs a formula through Homebrew |
| Homebrew cask | `toolbox install --cask firefox` | Installs an application through Homebrew |
| PyPI | `toolbox install --pip black` | Creates a private virtual environment and links its commands into `~/.toolbox/bin` |
| PDTM | `toolbox install --pdtm httpx` | Delegates installation to ProjectDiscovery Tool Manager |
| Local executable | `toolbox install ./demo --name my-demo` | Copies the executable and records its SHA-256 checksum |

Use `--brew` to consider both formulas and casks. To narrow a Homebrew search to a GitHub or GitLab repository owner, run `toolbox install jq --owner jqlang`. PyPI searches require an exact project name.

A path such as `./demo` or an existing file in the current directory selects local installation. Use an explicit source flag when a package and a local file share a name.

## Removal

```sh
toolbox remove jq --dry-run
toolbox remove jq
```

Toolbox checks its registry, installed Homebrew packages, and the PDTM directory. It can also look up a Python project by a command it provides. If several installations match, select one or narrow the search with `--formula`, `--cask`, `--brew`, `--pip`, `--pdtm`, or `--local`.

> [!WARNING]
> Review the package name before confirming. For example, if Homebrew provides `npm` through `node`, removing `npm` can remove the entire `node` formula. Removing a managed Python project deletes its whole virtual environment, including any files you added to it.

- Homebrew and PDTM can remove installations made outside toolbox.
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

The CLI uses Go's standard library and links to SQLite through cgo. Run these checks from the repository root.

```sh
go vet ./...
go test -race ./...
go build -o dist/toolbox .
./dist/toolbox --help
```

[GitHub Actions](../../actions/workflows/build.yml) builds and tests native binaries for macOS and Linux on arm64 and amd64. Download the matching artifact from a successful run and extract the enclosed tarball to preserve executable permissions.
