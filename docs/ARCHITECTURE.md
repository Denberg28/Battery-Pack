# Architecture — Battery Pack Builder Guide

## 1. Overview & Design Goals

**Battery Pack Builder Guide** is an offline-first Windows desktop application that guides DIY battery builders step by step through planning, cell grading, mechanical layout, insulation, spot welding, wiring, BMS harness verification, and final wrapping—specifically targeting common assembly failures (dead shorts, polarity flips, parallel voltage mismatch, group capacity imbalance, undersized nickel/wire, reversed bottom-side welds, and miswired BMS balance connectors).

### Key Architectural Decisions

1. **Zero-dependency Go + Embedded Vanilla Web UI:**
   - Compiles to a single ~7 MB portable `BatteryPackGuide.exe` with no installer, no runtime prerequisites, and zero third-party supply-chain packages.
   - Frontend assets (`web/`) are embedded via Go `embed.FS` and served strictly on `127.0.0.1` over an OS-assigned ephemeral port (`127.0.0.1:0`).
2. **Native Windows Window Launch & Clean Lifecycle:**
   - On Windows, `internal/launcher` detects Microsoft Edge (`msedge.exe`) and opens the app in frameless desktop app mode (`--app=http://127.0.0.1:<port>`), falling back to the system default browser (`rundll32 url.dll,FileProtocolHandler`).
   - Built with `-H=windowsgui` for release builds so no console window flashes.
   - To prevent orphaned background processes when the user closes the window, the frontend opens a lightweight Server-Sent Events connection (`/api/lifecycle/stream`). When active clients drop to zero, a configurable grace timer (default `5s`, safe across page refreshes) shuts the server down cleanly. An explicit **Exit App** button (`POST /api/shutdown`) terminates immediately.
3. **Single Authoritative Safety & Calculation Engine:**
   - All chemistry bounds, voltage delta limits, wire AWG tables, nickel strip ampacity tables, and the 9 assembly phases live in `internal/domain/`.
   - The backend exposes `/api/catalog` (read-only rules/phases/error reference) and `/api/evaluate` (deterministic calculation & safety validation). The UI renders backend results rather than re-implementing safety math.
4. **Resilient Offline Local Storage:**
   - `internal/storage/store.go` stores projects in JSON (`schemaVersion: 1`).
   - Default storage path: portable `./data/sessions.json` if a `data/` directory sits beside the executable, otherwise `%LOCALAPPDATA%\BatteryPackGuide\sessions.json` on Windows (`~/.local/share/BatteryPackGuide/sessions.json` on Linux). Overrideable via `--data-dir`.
   - Writes use temp-file + `Sync()` + backup rotation (`sessions.json.bak`) + atomic rename. If the primary file is corrupted, the store automatically recovers from `.bak` (or starts clean while preserving the corrupted file as `sessions.json.corrupt-<timestamp>` and surfacing a recovery banner to the user).

## 2. Module Map & Ownership

```
cmd/battery-pack-guide/main.go   Entry point, CLI flags, lifecycle wiring, embedded FS
internal/domain/
  types.go                       Authoritative data contracts (Project, Evaluation, Catalog)
  catalog.go                     Chemistries, AWG/nickel tables, 9 build phases, 8 error guides
  calculator.go                  Pure calculation, mismatch detection, group binning, BMS pin checks
internal/storage/
  store.go                       Mutex-guarded atomic JSON persistence, backup & corruption recovery
internal/server/
  server.go                      127.0.0.1 HTTP API, SSE lifecycle tracker, static embedded UI
internal/launcher/
  launcher.go                    OS-specific Edge app-window / default browser launcher
web/
  index.html                     Semantic single-page desktop workbench
  styles.css                     Authoritative design tokens, light/dark themes, print stylesheet
  app.js                         API client, state synchronization, phase gating, import/export
  diagram.js                     Pure SVG pack layout & top/bottom polarity/BMS tap renderer
```

## 3. HTTP API Contract (Loopback Only)

| Endpoint | Method | Purpose |
| --- | --- | --- |
| `/api/health` | `GET` | Version, status, storage path, recovery notices |
| `/api/catalog` | `GET` | Chemistries, cell formats, 9 build phases, common errors |
| `/api/projects` | `GET` | List all saved projects with computed summaries |
| `/api/projects` | `POST` | Create a new project (returns saved project + evaluation) |
| `/api/projects/{id}` | `GET` | Load one project + live evaluation |
| `/api/projects/{id}` | `PUT` | Save updated project + return live evaluation |
| `/api/projects/{id}` | `DELETE` | Delete project |
| `/api/evaluate` | `POST` | Stateless evaluation of a pack spec, cells, and BMS harness readings |
| `/api/export/{id}` | `GET` | Download versioned JSON backup of a project |
| `/api/import` | `POST` | Validate and import a JSON project backup |
| `/api/lifecycle/stream` | `GET` | SSE stream tracking active UI windows for clean auto-exit |
| `/api/shutdown` | `POST` | Immediate clean shutdown |

## 4. Failure & Recovery Behavior

| Failure Mode | Detection | Recovery Behavior |
| --- | --- | --- |
| Corrupted `sessions.json` | JSON decode error on load | Moves corrupt file to `.corrupt-<ts>`, loads `sessions.json.bak` if valid, reports warning via `/api/health` banner |
| Invalid user numeric input (e.g. `0S`, negative mAh, out-of-range voltage) | Backend validation in `EvaluateProject` and `PUT /api/projects/{id}` | Rejects invalid mutations with HTTP 400 or returns explicit `BLOCKED` safety findings without corrupting saved state |
| Parallel voltage mismatch (`ΔV > 0.10V`) | Cell grading engine | Flags `DANGER / BLOCKED` finding and locks Phase 2 gate until cells are balanced or quarantined |
| BMS balance harness miswiring / reversed tap | Pre-plug voltage check in Phase 8 | Flags exact failing pin (`B1..BS`) and blocks Phase 8 completion ("DO NOT PLUG INTO BMS") |
| Edge not installed on Windows | `launcher.go` path lookup miss | Falls back to default Windows browser (`rundll32 url.dll,FileProtocolHandler`) |
| User closes app window | SSE active-client count reaches 0 | Waits 5s grace period (survives reload), then flushes and exits cleanly |
| Port already in use (`--port` override) | `net.Listen` error | Fails fast with clear error; default port `0` selects a free ephemeral loopback port |

## 5. MVP Scope & Non-Goals

- **In Scope (MVP):** Offline Windows portable guide; multi-chemistry electrical/wire/nickel/BMS calculator; cell voltage/capacity grading with auto-binning and `ΔV` interlock; interactive SVG top/bottom polarity and balance-tap diagram; 9 gated assembly phases with pre-plug BMS multimeter verification; common-errors reference; atomic local persistence; JSON export/import; printable workshop bench sheet.
- **Non-Goals (MVP):** Live USB/Bluetooth BMS telemetry or hardware control; cloud sync or user accounts; 3D CAD/STL holder generation; automated spot-welder firmware control.
