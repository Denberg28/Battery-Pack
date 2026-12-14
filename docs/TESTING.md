# Testing & QA Gates — Battery Pack Builder Guide

## 1. Local Verification Commands

```bash
# Gate A — Static analysis & cross-platform build
go vet ./...
go build ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/BatteryPackGuide-windows-amd64.exe ./cmd/battery-pack-guide
GOOS=windows GOARCH=arm64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/BatteryPackGuide-windows-arm64.exe ./cmd/battery-pack-guide

# Gate B & C — Backend unit, safety, storage recovery, and HTTP/SSE lifecycle tests
go test -race -v ./...

# Gate B — Frontend pure logic & SVG diagram tests
node --test web/tests/*.test.mjs

# Gate A — Offline integrity check (no external http/https asset links in web UI)
! grep -rnE '(src|href)=["\x27]https?://' web/index.html web/styles.css web/app.js web/diagram.js

# Gate F — Deterministic package + SHA256 verification
./scripts/package.sh v0.1.0-rc.1
(cd dist && sha256sum -c SHA256SUMS.txt)
```

## 2. QA Gate Definitions

| Gate | Scope | Applicability | Pass Criteria |
| --- | --- | --- | --- |
| A — Source/build | `go vet`, Linux + Windows `amd64`/`arm64` builds, offline asset check, secret scan | Required | Zero errors, zero external runtime URLs, reproducible binaries |
| B — Behavior | Electrical calculator, cell grading `ΔV` gates, capacity auto-binning, BMS pre-plug pin validation, UI logic | Required | 100% of Go and Node unit tests pass |
| C — Regression | Atomic save, `.bak` corruption recovery, JSON export/import round-trip, SSE reload vs auto-exit lifecycle | Required | All recovery & lifecycle tests pass without data loss or leaked processes |
| D — Integration | Live loopback HTTP server + browser E2E walkthrough across all tabs, top/bottom SVG flip, gated phases, persistence reload | Required | Full user flow passes with zero console/page errors |
| E — HIL (Hardware-in-the-Loop) | Physical control/telemetry loops | **N/A** | Software-only offline guide; does not drive physical chargers, BMS hardware, or actuators |
| F — Delivery | Portable Windows ZIP packaging, `SHA256SUMS.txt`, GitHub Actions `windows-latest` native startup/API smoke test, plus manual Windows desktop launch test | Required for Stable (manual Windows check pending → Test Candidate) | Automated Windows CI smoke test + checksums pass; manual Windows 10/11 Edge `--app` GUI verification required before promoting to `v0.1.0` stable |

## 3. Manual Windows Desktop Acceptance Checklist (Required for Stable Promotion)

Run on a Windows 10 or Windows 11 PC/laptop (offline — Wi-Fi/Ethernet disconnected):

1. Verify `SHA256SUMS.txt` using PowerShell: `Get-FileHash .\BatteryPackGuide-v0.1.0-rc.1-windows-amd64.zip -Algorithm SHA256`.
2. Extract the ZIP to a local folder and double-click `BatteryPackGuide.exe`.
3. **Expected:** Opens cleanly in a frameless Edge app window (or default browser fallback) without flashing a command prompt; status badge shows `Offline · Saved locally`.
4. Create a `4S2P` pack, enter cell voltages with a `> 0.10V` mismatch, confirm Phase 2 flags `BLOCKED / DANGER`. Fix voltages to within `0.02V`, confirm `SAFE`.
5. Toggle **Top Side** / **Bottom Side** in the SVG Pack Diagram and verify polarity markers and balance tap voltages update cleanly.
6. Close the window, wait 6 seconds, and confirm `BatteryPackGuide.exe` exits cleanly in Task Manager (no orphaned process).
7. Re-launch `BatteryPackGuide.exe` and confirm the saved project reloads intact from `%LOCALAPPDATA%\BatteryPackGuide\sessions.json` (or `./data/sessions.json` in portable mode).

## 4. Verification Evidence Log

| Date (UTC) | Commit | Gate | Evidence Type | Result | Notes |
| --- | --- | --- | --- | --- | --- |
| 2026-12-14 | `main` (`v0.1.0-rc.1`) | A — Source/build | Build verified | PASS | `go vet ./...`, Linux + Windows `amd64`/`arm64` cross-builds, offline asset grep (0 external URLs), `SHA256SUMS.txt` verified |
| 2026-12-14 | `main` (`v0.1.0-rc.1`) | B — Behavior | Automated tested | PASS | `go test -count=1 -race ./...` (calculator, mismatch ΔV gate, auto-binner, BMS harness check) + `node --test web/tests/*.test.mjs` (4/4 pass) |
| 2026-12-14 | `main` (`v0.1.0-rc.1`) | C — Regression | Automated tested | PASS | Storage `.bak` corruption recovery, JSON export/import round-trip, CSRF cross-origin block (403), SSE reload grace & auto-exit |
| 2026-12-14 | `main` (`v0.1.0-rc.1`) | D — Integration | Browser E2E tested (Linux loopback) | PASS | Live `127.0.0.1:18442` walkthrough across all 5 views, ΔV block/recover, Top/Bottom SVG flip, Phase 8 negative polarity block → 4-pin PASS, Dark Mode, reload persistence; 4 polish fixes applied and re-verified via unit/build checks |
| 2026-12-14 | `main` (`v0.1.0-rc.1`) | E — HIL | N/A | N/A | Software-only offline guide; does not command physical chargers, BMS hardware, or actuators |
| 2026-12-14 | `da663c9` → `v0.1.0-rc.2` | F — Delivery (Automated CI) | CI tested (`ubuntu-latest` + `windows-latest`) | PASS | CI run `49412062908` passed both Ubuntu packaging/checksums and native Windows build + live startup/persistence/shutdown smoke test; tag `v0.1.0-rc.2` gates GitHub Release publication on both jobs |
| 2026-12-14 | `main` (`v0.1.0-rc.1`) | F — Delivery (Manual Windows Desktop GUI) | Human Windows desktop check | NOT TESTED | Edge `--app=` interactive GUI launch on a physical Windows 10/11 PC pending; release tier limited to **Test Candidate / Prerelease (`v0.1.0-rc.1`)** |

