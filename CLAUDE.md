# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

GoSync is a cross-platform CLI tool for synchronizing files between local machines and remote servers via SSH. It's a lightweight rsync alternative written in Go with zero external dependencies (stdlib only). UI strings and comments are in Italian.

## Build Commands

```bash
make build       # Build for current platform → build/gosync
make linux       # Linux AMD64 → build/gosync-linux-amd64
make windows     # Windows AMD64 → build/gosync-windows-amd64.exe
make darwin      # macOS AMD64+ARM64
make all         # All platforms (default)
make clean       # Remove build/ directory
make install     # Build + copy to /usr/local/bin/gosync
```

Version is injected at compile time via `-X main.version=$(VERSION)`.

## Running

```bash
gosync pull <server>[:<path>] [<local_path>] [--dry-run] [--delete] [--checksum] [--verbose]
gosync push <server>[:<path>] [<local_path>] [--compress] [--exclude .git,vendor]
gosync list      # Show configured servers
gosync config    # Show configuration
```

## Testing

No test suite exists yet. To run tests if added: `go test ./...`

## Architecture

The codebase (~1,300 LOC) is organized into five packages:

- **`cmd/main.go`** — CLI entry point. Parses subcommands (`pull`, `push`, `config`, `list`, `version`) via `flag.FlagSet`. Routes to handler functions. Merges config file values with CLI flag overrides.

- **`pkg/sync/engine.go`** — Core sync orchestrator. `Engine.Run()` executes a 4-step pipeline: Connect → Scan → Diff → Transfer. Diff compares by size+mtime (default) or MD5 checksum. Supports both pull (download) and push (upload) with optional gzip compression for files >4KB.

- **`pkg/sync/config.go`** — JSON config management. Config lives at `~/.config/gosync/config.json` (Linux/macOS) or `%APPDATA%\gosync\config.json` (Windows). Stores named server definitions and default options (exclude patterns, compress, checksum).

- **`pkg/ssh/client.go`** — SSH wrapper that shells out to the system `ssh` binary (not a Go SSH library). Uses `sshpass` for password auth if available. Key methods: `Run()` (execute remote command), `RunStream()` (streaming output for large files), `ReadFile()`/`WriteFile()` (file transfer via `cat`).

- **`pkg/checksum/checksum.go`** — File scanning and MD5 checksums. `ScanLocal()` walks local directories. `GenerateRemoteScanScript()` produces a bash script using `find`+`stat` that runs on the remote. `ExcludeRules` supports exact path, directory prefix, filename, and glob matching.

- **`pkg/ui/ui.go`** — Terminal UI with ANSI colors, animated spinners, progress bars with speed calculation, and formatted summary output.

### Key Design Decisions

- **System SSH subprocess** instead of Go SSH library — avoids CGO, reuses system SSH config/keys, works cross-platform.
- **Remote scanning via generated bash scripts** — a single `find`+`stat` script is sent to the remote to minimize SSH round-trips.
- **Batch operations** — remote `mkdir -p` batched before uploads; remote deletes chunked in groups of 100 to avoid command-line length limits.
- **Streaming transfers** — pull uses `RunStream()` for constant memory usage regardless of file size.
