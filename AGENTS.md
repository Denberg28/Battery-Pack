# AGENTS.md — Battery Pack Builder Guide

This repository follows the shared engineering standards from `Denberg28/Agents_md/AGENTS.md`, adapted for the **Battery Pack Builder Guide** Windows offline desktop application.

Prioritize safety, correctness, reliability, recoverability, security, compatibility, and maintainability. Prefer free-first, lightweight solutions with zero unnecessary dependencies. Never invent measurements, compatibility, test results, or completion.

## 1. Project Context & Architecture Boundaries

- **Target platform:** Windows 10/11 (`amd64`, `arm64`) as a single portable executable (`BatteryPackGuide.exe`), fully offline.
- **Stack:** Go 1.24 standard library backend (`cmd/battery-pack-guide`, `internal/domain`, `internal/storage`, `internal/server`, `internal/launcher`) + embedded Vanilla HTML/CSS/ES6 JS frontend (`web/`).
- **Authoritative rules:**
  - Electrical, chemistry, wire AWG, nickel ampacity, voltage mismatch, and assembly phase rules live once in `internal/domain/`. Do not duplicate safety thresholds in UI code; serve them from `/api/catalog` and compute authoritative assessments server-side via `/api/evaluate`.
  - Visual theme tokens, spacing, typography, and print rules live once in `web/styles.css`.
  - Persistent local state is owned exclusively by `internal/storage/store.go` using atomic temp-file writes and `.bak` fallback.
- **No external runtime dependencies:** No CDN assets, no remote fonts, no telemetry, no outbound network access at runtime. Server binds strictly to `127.0.0.1`.

## 2. Code Sections, Manual Edits & Minimal Structure

- Organize authored code into coherent sections separated by blank lines with searchable headings (`UI — Theme colors`, `Safety — Voltage limits`, `Storage — Atomic write`, etc.) explaining purpose, what to edit, and expected result.
- Keep modules small, directional, and free of circular imports.
- Update `docs/CODE_EDIT_GUIDE.md` whenever tunable settings, safety limits, or UI tokens are added or moved.
- Validate any change to electrical or safety thresholds (`internal/domain/catalog.go`, `internal/domain/calculator.go`) with unit tests before delivery.

## 3. Verification & QA Gates

Required gates are declared in `docs/TESTING.md`:

- **Gate A — Source/build:** `go vet ./...`, `go build ./...`, Windows cross-compile (`GOOS=windows GOARCH=amd64` and `arm64`), static/secret checks.
- **Gate B — Behavior:** `go test -race ./...` (calculator, mismatch checker, harness verification, storage recovery, API) and `node --test web/tests/*.test.mjs`.
- **Gate C — Regression:** Lifecycle auto-exit, corrupted store recovery, backup restore, print/export paths, and schema compatibility.
- **Gate D — Integration:** Live loopback HTTP server + browser E2E walkthrough covering pack creation, cell grading, SVG top/bottom polarity toggle, gated phases, pre-plug BMS harness verification, persistence reload, and export/import.
- **Gate E — Hardware / Physical Control:** **N/A** (software-only assembly guide; does not command physical chargers, BMS hardware, or actuators). Physical Windows desktop UI validation is tracked under Gate F.
- **Gate F — Delivery:** Versioned portable Windows ZIPs, SHA256 checksums, Windows CI native smoke test, changelog, install/rollback docs. Missing manual interactive Windows desktop check limits publication to a **Test Candidate / Prerelease** until verified on Windows.

## 4. Release & Project Memory

- Follow semantic versioning (`vMAJOR.MINOR.PATCH` or `vMAJOR.MINOR.PATCH-rc.N` for test candidates).
- Never reuse published tags or overwrite stable artifacts.
- Keep `README.md`, `CHANGELOG.md`, `docs/ARCHITECTURE.md`, `docs/TESTING.md`, `docs/CODE_EDIT_GUIDE.md`, and `docs/KNOWN_ISSUES.md` synchronized with actual code.
