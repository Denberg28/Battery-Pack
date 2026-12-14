# Battery Pack Builder Guide (Windows Offline Workbench)

A lightweight, **100% offline Windows desktop guide** for planning, grading, wiring, and assembling DIY lithium battery packs (`18650`, `21700`, `32700`, and prismatic cells in `Li-ion`, `LiFePO4`, or `LTO`) with active safety interlocks designed to prevent the most common assembly failures:

- **Dead shorts** (positive terminal to negative can rim, bare wire crossovers, loose metal on the bench)
- **Polarity flips** (single reversed cell in a parallel group, mirror-image bottom-side flip mistakes)
- **Cell & group mismatch** (paralleling cells with dangerous `ΔV` inrush current, unbalanced series group capacity)
- **Undersized wiring / counterfeit strips** (nickel-plated steel overheating, undersized AWG or missing main fuse)
- **BMS destruction** (soldering live harnesses or plugging in a misordered/reversed balance connector)

> **Safety Notice:** Lithium battery packs store high energy and can cause severe burns, arc flash, toxic fumes, or fire if shorted or mishandled. This software assists planning and verification, but **never replaces calibrated multimeter checks, proper PPE, insulated tools, and fire-safe bench practices.**

---

## Features

1. **Pack Spec & Safety Calculator:** Computes nominal/full/cutoff voltages, Ah, Wh, cell count, pack CDR utilization, estimated pack internal resistance, high-voltage DC shock hazard (`≥48V–50V`), pure nickel/busbar ampacity, silicone copper wire AWG, DC inline fuse rating, and chemistry-matched BMS specs.
2. **Cell Grading & Parallel `ΔV` Interlock:** Logs cell voltages, capacities, internal resistance, torn wraps, and quarantined cells (manual entry, `S×P` generator, or CSV paste). Enforces `ΔV ≤ 0.05V` safe threshold (`> 0.10V` hard block) and runs greedy series-group capacity auto-binning.
3. **Interactive SVG Layout & Top/Bottom Flip Diagram:** Renders serpentine `S×P` cell polarity, positive barley-paper insulator ring markers, inter-group fish paper barriers, pure nickel strips, main `B-`/`B+` take-offs, and clickable BMS balance taps (`B-`, `B1..BS`) with expected cumulative voltages. Includes an explicit **Bottom Side (Flipped L↔R)** view to eliminate mirror-flip welding errors.
4. **9-Phase Gated Step-by-Step Build Guide:** Sequential workflow with "Error Prevented" callouts, recovery instructions, and an embedded **Phase 8 Pre-Plug Multimeter Verification Gate** that validates every balance pin's polarity and step voltage before instructing you to plug the harness into the BMS.
5. **Common Errors Reference:** Filterable troubleshooting guide covering 8 classic DIY assembly failures (symptom, root cause, prevention, and safe recovery).
6. **Local Offline Persistence & Printable Bench Sheet:** Atomic JSON storage with `.bak` corruption recovery, portable `./data/` folder mode, JSON project export/import, light/dark themes, and `@media print` workshop bench sheet.

---

## Installation & Usage (Windows 10 / 11)

No installer, admin privileges, internet connection, or external runtimes are required.

1. Download `BatteryPackGuide-<version>-windows-amd64.zip` (or `arm64` for Windows on ARM) and `SHA256SUMS.txt` from [Releases](https://github.com/Denberg28/Battery-Pack/releases).
2. Verify integrity in PowerShell:
   ```powershell
   Get-FileHash .\BatteryPackGuide-v0.1.0-rc.1-windows-amd64.zip -Algorithm SHA256
   ```
3. Extract the ZIP to any local folder and double-click **`BatteryPackGuide.exe`**.
   - The app binds strictly to `127.0.0.1` on an ephemeral local port and opens in a dedicated Microsoft Edge app window (with automatic fallback to your default browser).
   - Closing the window cleanly shuts down the background process after a 5-second reload-safe grace period. You can also click **Exit App** at any time.
4. **Storage location:**
   - Default: `%LOCALAPPDATA%\BatteryPackGuide\sessions.json` (with automatic `.bak` backup).
   - Portable mode: create an empty `data` folder beside `BatteryPackGuide.exe` to keep all saves inside that folder.

### Upgrade & Rollback

- **Upgrade:** Close the running app, replace `BatteryPackGuide.exe` with the newer version, and launch. Your saved `sessions.json` is preserved automatically (schema versioned). Export a JSON backup first if desired.
- **Rollback:** Replace `BatteryPackGuide.exe` with the previous verified release ZIP. If needed, restore `sessions.json.bak` over `sessions.json` or re-import an exported `.battery-pack.json` file.

---

## Build & Verify from Source

**Prerequisites:** Go `1.24+` (zero third-party Go modules) and Node.js `22+` (only for frontend unit tests; zero npm packages).

```bash
# Run static checks and all backend unit/storage/API/lifecycle tests
go vet ./...
go test -race -v ./...

# Run frontend SVG layout and CSV parser tests
node --test web/tests/*.test.mjs

# Run locally in dev mode (binds 127.0.0.1)
go run ./cmd/battery-pack-guide --port 8080 --no-browser --no-auto-exit

# Package Windows amd64/arm64 portable ZIPs + Linux binary + SHA256SUMS.txt
chmod +x scripts/package.sh
./scripts/package.sh v0.1.0-rc.1
(cd dist && sha256sum -c SHA256SUMS.txt)
```

---

## Documentation & Manual Edit Guide

- [Architecture & API Contract](docs/ARCHITECTURE.md)
- [Code Edit Guide (Authoritative Settings & Symbols)](docs/CODE_EDIT_GUIDE.md)
- [Testing, QA Gates & Manual Windows Checklist](docs/TESTING.md)
- [Known Issues & Release Limitations](docs/KNOWN_ISSUES.md)
- [Changelog](CHANGELOG.md)
