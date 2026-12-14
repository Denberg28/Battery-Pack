# Changelog

All notable changes to **Battery Pack Builder Guide** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.0-rc.2] — 2026-12-14 (Test Candidate / Prerelease)

### Added
- Automated gated GitHub Actions release publication (`publish-release` job in `.github/workflows/ci.yml`) that publishes verified Windows `amd64`/`arm64` ZIPs, Linux binary, and `SHA256SUMS.txt` only after both `verify-linux` and `verify-windows` pass.

## [0.1.0-rc.1] — 2026-12-14 (Initial Tagged Baseline)

### Added
- **Offline Windows Portable Application (`BatteryPackGuide.exe`)**: Zero-dependency Go 1.24 + embedded Vanilla HTML/CSS/ES6 JS desktop app serving strictly on `127.0.0.1` with automatic Edge `--app` window launch, default-browser fallback, and SSE auto-exit lifecycle management.
- **Pack Configurator & Safety Calculator**: Supports Li-ion NMC/NCA, LiFePO4, and LTO chemistries; computes voltage range, capacity, Wh energy, cell count, discharge margin, pure nickel strip sizing (warns against nickel-plated steel), silicone wire AWG, main inline fuse rating, high-voltage DC shock hazard flags (>48V), and BMS specs.
- **Cell Grading & Parallel Mismatch Checker**: Enforces damaged/over-discharged cell quarantine, `ΔV ≤ 0.05V` safe parallel threshold (`> 0.10V` hard block), and greedy Repackr-style series group capacity balancing with `%` spread alerts.
- **Interactive SVG Pack Layout & Polarity Diagram**: Dynamic serpentine `S×P` layout with **Top Side / Bottom Side** flip view, `+`/`-` polarity cues, fish-paper insulation zone callouts, main `B-`/`B+` take-off points, and clickable BMS balance taps (`B-`, `B1..BS`) showing expected cumulative voltages.
- **9-Phase Gated Step-by-Step Build Guide**: Covers workspace safety, cell grading, mechanical layout, positive terminal insulator rings, spot welding, main leads & fuse, BMS wiring, **Pre-Plug Multimeter Harness Verification Gate** (pin-by-pin voltage & polarity check before plugging in BMS), and final wrapping/labeling.
- **Common Assembly Errors Reference**: 8 detailed failure-mode cards covering symptoms, root causes, prevention rules, and safe recovery steps.
- **Local Offline Persistence & Bench Sheet**: Atomic JSON storage with `.bak` corruption recovery, portable `./data/` mode, JSON project export/import, light/dark themes, and `@media print` workshop bench sheet.
- **Automated Verification & CI**: Go unit/API/lifecycle/storage tests, Node.js frontend logic tests, and GitHub Actions CI across `ubuntu-latest` and `windows-latest` with native Windows executable smoke testing.

### Notes
- Published as a **Test Candidate (`-rc.1`)** pending manual interactive GUI validation on a physical Windows 10/11 desktop.
