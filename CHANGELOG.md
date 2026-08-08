# Changelog

All notable changes to Numen are documented in this file.

## [Unreleased]

### Added

- Browser Web UI with local token login, session and role switching, streaming chat, memory, skills, approvals, traces, and operator pages.
- Local IM gateway with scan-and-bind flow, message send/receive, and session/role commands.
- Cross-entry identity and approval parity for CLI, REST, browser, and IM.
- Replaceable shared persistence backed by PostgreSQL, including sessions, runs, traces, approvals, tool executions, memory, semantic index, skills, and reviews.
- Shared-mode startup rejection, runtime failure propagation, and restart recovery.
- Official Dockerfile, docker-compose shared-persistence demo, Makefile, `.dockerignore`, and `.env.example`.
- Docker deployment guide under `docs/docker.md`.

### Changed

- Storage selection now supports `memory`, `file`, and `shared` modes.
- Tool execution records carry `entry` and support listing across runs.

### Security

- Example model and semantic configs now use environment-variable API keys instead of inline credentials.
