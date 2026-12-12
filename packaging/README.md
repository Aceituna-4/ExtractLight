# Packaging templates

These are **templates**, not published packages. Fill in the version and the SHA-256 of the
released `ExtractLight-Setup.exe` (both are shown on the GitHub release) before submitting.

- `scoop/extractlight.json`: manifest for a personal Scoop bucket (`scoop bucket add ...`).
  Note: the setup is a wizard, not a silent installer, so Scoop only downloads it; running it
  is still manual. Adjust once the installer supports a silent switch.
- `winget/`: a winget manifest set. Submit it to `microsoft/winget-pkgs` with `wingetcreate`
  (`wingetcreate new <release URL>`), which computes the hash and validates the files.

Nothing here is submitted automatically.
