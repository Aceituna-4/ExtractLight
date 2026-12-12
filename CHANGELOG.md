# Changelog

## 1.8.0 - Everyday comfort

- **Summary and "Open folder"**: when an extraction finishes you see how many files were written, their size, the time it took and, in destructive mode, the space freed, with a button to open the folder. Failures offer **Copy details**.
- **Existing files**: instead of stopping with an error, ExtractLight asks what to do (keep both, skip, replace) and can apply the answer to the rest of the run. The default can be set in **Options…** (ask, keep both, skip or replace).
- **Space check**: for ZIP and 7z the size once extracted is read from the archive index, and you are warned before starting if the destination drive cannot hold it. RAR and TAR/stream formats are not checked because their size is not cheap to know in advance.
- **No more `Photos\Photos\`**: when "folder named after the archive" is used and the archive's only content is a folder with the same name, that folder's contents are moved up one level.
- **Pause / Resume** button in the progress window.
- **Progress on the taskbar button**, including paused state.
- **Options…** in the management window: open the folder automatically, play a sound when finished, and the default for existing files. Stored in `%APPDATA%\ExtractLight\options`, never sent anywhere.
- All new texts are translated into the ten interface languages.
- Version 1.8.0.0 in the executable and in Installed apps.
- Note for maintainers: the new Windows-only interface parts (taskbar progress, conflict and result dialogs, options) were compile-checked and vetted but not yet exercised on a real Windows desktop; try them by hand before releasing.

## 1.7.0 - Ten interface languages

- The interface is available in English, Spanish, Portuguese, French, German, Russian, Simplified Chinese, Japanese, Korean and Arabic. It follows the Windows display language, then the saved choice, and falls back to English for unsupported languages.
- The language picker lays the languages out in a grid and labels each one with its own name, so the right entry is recognizable before switching.
- `EXTRACTLIGHT_LANG` now accepts any of the supported language codes (`en`, `es`, `pt`, `fr`, `de`, `ru`, `zh`, `ja`, `ko`, `ar`), including regional tags such as `pt-BR` or `zh-CN`.
- Missing translations fall back to English per key instead of showing the internal key, and the catalog test rejects a language with a missing entry or a mismatched format verb.
- Wording review of the translations: clearer "free the original's space" menu items, the French label for "Show more options", capitalization in German and Russian, and smaller fixes in Spanish, Portuguese, Chinese, Japanese, Korean and Arabic.
- Version 1.7.0.0 in the executable and in Installed apps.

## 1.6.0 - English and Spanish interface

- The app, documentation and source comments are now in English.
- The interface is available in Spanish and English. It follows the Windows display language and falls back to English when it is neither; `EXTRACTLIGHT_LANG` (`en` or `es`) overrides the choice for testing.
- The installed app has a **Language…** button in its management window. The choice is saved in `%APPDATA%\ExtractLight`, survives restarts and rewrites the context menu in the selected language.
- Command-line modes and registry identifiers are in English (`here`, `folder`, `choose` and their `-free` variants). Upgrading removes the old keys before registering the new ones.
- An acceptance of the destructive warning made with 1.5.x is kept when upgrading, so the warning is not shown again.
- "Support on Ko-fi" button at the end of setup, in the post-install notice and in the management window. It only opens the browser when clicked.
- New README with banner, badges, illustrative animation and one-command install.
- Issue templates for bugs and feature requests.
- Version 1.6.0.0 in the executable and in Installed apps.

## 1.5.3 - Release: own manifest and consistent notices

- The manifest now declares system DPI awareness, which is what the design assumes: the interface is measured once with the system DPI and Windows scales the whole window on monitors with a different scale. It previously declared `permonitorv2,system`, enabling per-monitor mode without the code handling it.
- The manifest and version are generated from `winres.json` with `go-winres make`, in both the script and CI, instead of `go-winres simply`. Icon, description, execution level and common controls v6 are unchanged.
- New logo and icon: a white feather on a rounded green tile, redrawn on each build with `tools/icon`.
- The amber notice in destructive progress no longer promises unconditional progressive freeing: it says it happens "if the format and disk allow it", matching the confirmation and documentation.
- The destructive warning states that space is freed gradually while extracting, except on formats or disks that do not allow it.
- Version 1.5.3.0 in the executable and in Installed apps.

## 1.5.2 - Visual identity and icon resources

- New identity: a solid block with a slot of light, legible at 16 px. The icon is generated in code by `tools/icon` in nine sizes, including 20 and 40 px for 125% and 150% scaling.
- Flat native interface: one surface, one accent, Segoe UI. The window follows the system light/dark theme and the title bar is adjusted through DWM.
- Custom 6 px progress bar: track, processed part and, in destructive mode, the space already returned to disk in another shade. Adds percentage, speed, time left and an amber notice only when the original will be deleted.
- The setup wizard shows the four real steps with their state (`○`, `•`, `✓`, `✗`, `–`), with no simulated bars; the shortcut is optional.
- System DPI awareness is declared and the layout scales from the system DPI.
- Fixed `ExtractName` on Windows: `filepath.Base` read `a:b.zip` as a path with a volume and returned `b.zip`.
- The desktop shortcut uses the system's known folder, also when OneDrive redirects profile folders.
- `humanBytes` also shows TB.
- Context menu `Icon` values store the unquoted executable path and resource index (`,0`), not a command line.
- Setup checks that the executable contains the icon and verifies the icon path written for the main item and each action.
- The build removes any old `.syso` and generates a new one from `ExtractLight.ico` with `go-winres`.
- The build script sets `GOOS=windows`, `GOARCH=amd64` and `CGO_ENABLED=0`, so a Go install reporting `windows/386` still produces a Windows x64 executable.

## 1.5.1 - Submenu fix

- The "ExtractLight" item opened as a plain action and Windows reported that the file had no associated app. The submenu is now registered with nested `shell` subkeys and `SubCommands` instead of `ExtendedSubCommandsKey`.
- The icon is also set on each submenu action.

## 1.5.0 - Six actions: three destinations in normal and destructive mode

- The submenu now has six actions in two groups: extract here, to a folder named after the archive, or to a chosen destination, plus their three "free the original" variants.
- New command-line modes: `carpeta`, `elegir`, `carpeta-liberar`, `elegir-liberar` (`aqui` and `aqui-liberar` are kept). Mode, destination and registry logic is centralized in `modes.go`.
- "Choose destination" uses the native Windows folder picker. Cancelling it ends without extracting or asking for confirmation.
- The destructive warning applies to all three destructive actions, is shown only until first accepted (remembered in `%APPDATA%\ExtractLight`), appears after the destination is chosen and defaults to "No".
- The automatic folder name also strips `.tar.*` and `.partN`, replaces characters invalid on Windows and avoids reserved names.
- With several files selected, "folder named after the archive" creates one folder per file.
- Install, verify and uninstall share a single list of registry entries; fixed the final check, which still looked for 1.2.0 keys. Added a separator before the destructive group.
- Fixed: `ui_windows.go` imported `path/filepath` without using it and did not compile for Windows.
- Added automated tests (`modes_test.go`).
- The extraction engine (`extract.go`, `extract_generic.go`, `punch_*.go`) was not changed apart from moving `ExtractName`.

## 1.4.0 - Compact dual extraction

- The context submenu is reduced to two actions: normal and destructive extraction.
- Normal extraction leaves the archive untouched.
- Destructive extraction progressively frees consumed blocks when the format and filesystem allow it, and deletes the rest of the original on success.
- Confirmation is requested before consuming the original.
- The progress window distinguishes processed from freed space.
- Overwrite protection and output path validation are kept.

## 1.3.0 - Security review and release preparation

- Extraction keeps the original archive; the source is no longer punched or deleted.
- Archives are opened read-only.
- The output path is validated and pre-existing symbolic links inside the destination are rejected.
- The progress window states that the original is kept and is no longer always on top.
- Documentation updated to match actual behavior.
- Added a CI workflow to test, vet and build on Windows with Go 1.24.

## 1.2.0

- Cascading context menu with three actions.
- Forest green / lime icon and palette.
- Progress window with ExtractLight visual identity.
