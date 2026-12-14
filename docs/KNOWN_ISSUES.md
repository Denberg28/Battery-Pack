# Known Issues & Limitations

## Current Material Defects (Critical / High)

None known at this commit.

## Known Limitations (v0.1.0-rc.1)

1. **Interactive Windows Desktop UI Not Yet Human-Validated on Physical Windows PC:**
   - Automated unit tests, API tests, native Windows binary build, and headless startup/API/storage smoke tests run in GitHub Actions on `windows-latest`.
   - Visual/interactive layout and workflow verification runs against the live loopback server in a Chromium browser on Linux.
   - Launching the `-H=windowsgui` executable in Edge `--app=` mode on a physical Windows 10/11 desktop has not yet been human-verified; therefore `v0.1.0-rc.1` is published as a **Test Candidate / Prerelease**, not a stable release.
2. **Unsigned Windows Portable Executable:**
   - No Authenticode code-signing certificate is configured. Windows SmartScreen may show an "Unknown publisher" prompt on first launch; verify the downloaded ZIP against `SHA256SUMS.txt` before running.
3. **Inspiration Post Reference:**
   - The original Reddit short link (`https://www.reddit.com/r/diybattery/s/ik82QUJx6M`) could not be fetched directly during initial build due to Reddit access restrictions; assembly guidance was authored around the stated DIY lithium pack failure modes (short circuits, polarity flips, cell/group mismatch, bottom-side flip wiring, insulation, BMS harness pinout, and fire safety).
4. **No Live Hardware / BMS Communication (By Design for MVP):**
   - Voltage and capacity readings are entered manually from the builder's multimeter or capacity tester. Always verify measurements with a calibrated multimeter; software guidance never replaces safe bench discipline.
