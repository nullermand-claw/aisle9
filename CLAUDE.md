# CLAUDE.md

This file provides guidance to Claude Code when working with code in this repository.

## Project Overview

Aisle9 is a Go CLI that collects movie showtime data from Fandango to build reservation timeseries. Data is stored in SQLite.

## Commands

```bash
# Build
go build -o aisle9 .

# Test
go test ./...
go test ./internal/fandango/ -v

# Run
./aisle9 showtimes -c config.yaml --file data.json
./aisle9 showtimes -c config.yaml --file data.json --date 2026-02-28

# Code generation
make sqlc    # regenerate sqlc queries
make proto   # regenerate gRPC protobuf
```

## Architecture

Go 1.24 CLI using Cobra. Internal packages:

- **`internal/fandango/`** -- Fandango API response types and parsing
- **`internal/model/`** -- Domain types: Theater, Movie, Showtime, Run
- **`internal/config/`** -- YAML config loading with defaults
- **`internal/store/`** -- SQLite store (pure-Go driver, WAL mode). Uses sqlc-generated queries.
- **`internal/dashpb/`** -- gRPC protobuf (skeleton)
- **`cmd/`** -- Cobra subcommands

## Conventions

- Use sqlc for SQL query generation
- No CGO dependencies (use modernc.org/sqlite)
- UUIDv7 for all primary keys
- Tools go in `tools/` directory, each in its own subdirectory
- Do NOT include "Co-Authored-By: Claude" lines in git commit messages
