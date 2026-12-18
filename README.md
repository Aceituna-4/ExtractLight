<p align="center"><img src="docs/demo.gif" alt="Illustrative animation of destructive extraction: the ZIP frees disk space while it is extracted and is deleted at the end" width="100%"></p>

<h1 align="center"><img src="ExtractLight-logo.png" alt="" width="40"> ExtractLight</h1>

<p align="center">
  <a href="https://github.com/Aceituna-4/ExtractLight/releases/latest"><img src="https://img.shields.io/github/v/release/Aceituna-4/ExtractLight" alt="Latest release"></a>
  <a href="https://github.com/Aceituna-4/ExtractLight/actions/workflows/windows-build.yml"><img src="https://github.com/Aceituna-4/ExtractLight/actions/workflows/windows-build.yml/badge.svg" alt="Build"></a>
  <a href="https://github.com/Aceituna-4/ExtractLight/releases"><img src="https://img.shields.io/github/downloads/Aceituna-4/ExtractLight/total" alt="Downloads"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%7C%2011%20x64-0078d4" alt="Windows 10 and 11 x64">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="MIT license"></a>
  <a href="https://ko-fi.com/aceituna_4"><img src="https://img.shields.io/badge/Ko--fi-Support-ff5e5b?logo=ko-fi&logoColor=white" alt="Support on Ko-fi"></a>
</p>

**Extract big archives even when your disk can't hold both the archive and its contents.** ExtractLight's destructive mode frees the archive's space while it extracts, when the format and filesystem allow it. It runs from the Windows Explorer right-click menu with no main window, handles RAR, ZIP, 7z, TAR and more, and works alongside your usual extractor. The installed app also converts archives between ZIP, 7z, TAR and TAR.GZ.

> The animation above is an illustration, not a screen capture.

## Language

The interface is available in English, Spanish, Portuguese, French, German, Russian, Simplified Chinese, Japanese, Korean and Arabic. It follows the Windows display language and falls back to English for anything else. To change it, open the installed app (`%LOCALAPPDATA%\Programs\ExtractLight\ExtractLight.exe` or its desktop shortcut) and use **Language…**; the choice is saved in `%APPDATA%\ExtractLight` and the context menu is rewritten to match. For portable or scripted use, `EXTRACTLIGHT_LANG` overrides both with any supported code (`en`, `es`, `pt`, `fr`, `de`, `ru`, `zh`, `ja`, `ko`, `ar`), including regional tags such as `pt-BR`.

## One-command install

Paste this into PowerShell:

```powershell
iwr https://github.com/Aceituna-4/ExtractLight/releases/latest/download/ExtractLight-Setup.exe -OutFile "$env:TEMP\ExtractLight-Setup.exe" -UseBasicParsing; & "$env:TEMP\ExtractLight-Setup.exe"
```

It downloads the latest release and opens the setup wizard. The installer is **not code-signed**, and downloading it this way will normally not trigger the SmartScreen warning. To verify it, compare the output of `Get-FileHash "$env:TEMP\ExtractLight-Setup.exe"` with the SHA-256 in the [release](https://github.com/Aceituna-4/ExtractLight/releases/latest).

Installed and saving you time? [Support the project on Ko-fi](https://ko-fi.com/aceituna_4).

## Manual download

Get `ExtractLight-Setup.exe` from [GitHub Releases](https://github.com/Aceituna-4/ExtractLight/releases) and run it. No administrator rights needed. Since the releases are unsigned, SmartScreen may warn you: check the published SHA-256 and choose **More info > Run anyway** if you trust the file. The code is public and you can build it yourself.

## Context menu

Right-click a supported file and open the single **ExtractLight** item. Its submenu has six actions in two groups.

**Normal extraction** (the original archive is left untouched)

1. **Extract here**: in the archive's folder.
2. **Extract to a folder named after the archive** (`Photos.zip` → `Photos`; `Data.tar.gz` → `Data`).
3. **Choose destination…**: opens the native Windows folder picker.

**Destructive extraction** (consumes the original; asks for confirmation)

4. **Extract here and free the original**.
5. **Extract to a folder named after the archive and free the original**.
6. **Choose destination and free the original**.

There is no main window: you only see the folder picker (for "Choose destination") and the progress window. Cancelling the picker extracts nothing. With several files selected, "folder named after the archive" creates one folder each, and "Choose destination" uses the same folder for all.

On Windows 11 the actions may appear under **Show more options**.

## Normal and destructive extraction

**Normal** extraction never modifies or deletes the archive.

**Destructive** extraction tries to return the compressed data's space to the disk as it is processed, instead of deleting the file only at the end. The original is opened for writing, marked as sparse, and the blocks already read are punched out, keeping a small margin behind the reader. On success, whatever remains is deleted (including every volume of a multipart RAR).

The **first time** you accept a destructive extraction a warning explains that it **cannot be undone**; it is not shown again until you reinstall. If you cancel, a read or write fails, the disk fills up, an output file already exists or the power goes out, the original may be left partially consumed and unrecoverable. Use it only if you do not need the archive or have another copy.

Limitations: progressive freeing needs a filesystem with sparse files (NTFS/ReFS) and a format that tells which data is no longer needed; otherwise extraction continues and the space is recovered when the original is deleted at the end. For password-protected RARs nothing is freed until the first file comes out complete with a correct CRC. Freeing has not been verified for every format or filesystem.

## Archive converter

The installed app (`%LOCALAPPDATA%\Programs\ExtractLight\ExtractLight.exe` or its desktop shortcut) has a **Converter…** button. It repackages an archive without touching the original:

1. Choose the source archive: RAR (including multipart sets), ZIP, 7z, TAR or compressed TAR.
2. Choose the output format: ZIP, 7z, TAR or TAR.GZ.
3. Choose where to save it. The suggested name is the source name with the new extension, next to the source; you can pick another folder or name.

If the destination already exists, ExtractLight asks before replacing it. If a conversion fails or is cancelled, the partial output is removed; when replacing an existing file, the previous file is kept unless the new archive finishes. Password-protected RARs ask for the password. Links inside the archive are skipped.

The executable also accepts a command line:

```powershell
& "$env:LOCALAPPDATA\Programs\ExtractLight\ExtractLight.exe" convert "C:\Downloads\archive.rar" "C:\Downloads\archive.zip"
```

The output format is taken from the output extension (`.zip`, `.7z`, `.tar`, `.tar.gz` or `.tgz`), and replacing an existing file asks for confirmation.

## Installation details

The app is installed in `%LOCALAPPDATA%\Programs\ExtractLight` and registers the context menu for your user only. It creates no Start menu shortcut; a desktop shortcut is optional. It shows up in **Settings > Installed apps**, and uninstalling removes the menu entries and the shortcut.

To update, run the new installer. If Explorer does not show the changes right away, restart it.

## Supported formats

- RAR, including multipart sets supported by the engine.
- ZIP.
- 7z (as far as the library supports it).
- TAR and compressed TAR: `.tar.gz` / `.tgz`, `.tar.bz2` / `.tbz2`, `.tar.xz` / `.txz`.
- Compressed streams: `.gz`, `.bz2`, `.xz`, `.lz4`, `.zst`, `.br` and `.lz`.

Exact support depends on the variant and features used to create the file. Encrypted files may ask for a password when the format and engine allow it.

Conversion input: RAR (including multipart sets), ZIP, 7z, TAR and compressed TAR. Conversion output: ZIP, 7z, TAR and TAR.GZ (`.tar.gz`).

## Build on Windows

Requirements: 64-bit Windows, Go 1.25.5 or later, and Internet access on the first build to download dependencies.

1. Open this folder on Windows.
2. Run `build_windows.bat`.
3. The installer appears in `dist\ExtractLight-Setup.exe`.

The script targets `windows/amd64` with CGO disabled. It redraws the icon with `go run ./tools/icon` and generates the Windows resources (icon, manifest and version, defined in `winres.json`) with `go-winres`.

## Tests

`go test ./...` covers the six modes, folder naming, destinations, picker cancellation, destructive confirmation, the archive converter (multipart RAR and round trips through every output format, overwrite and failure cleanup, entry name sanitization), the consistency of the registry entries and the message catalog. It does not replace a real test in Windows Explorer (see `PUBLICATION_CHECKLIST.md`).

## Code signing policy

Current status: releases are **not code-signed**, so SmartScreen may show a warning.

The project uses an OSI-approved license and includes no proprietary components. If accepted into the free [SignPath Foundation](https://signpath.org/) program, signing will happen in continuous integration and will be credited as:

> Free code signing provided by SignPath.io, certificate by SignPath Foundation.

Project roles: committers and reviewers: [Aceituna-4](https://github.com/Aceituna-4); approvers: [Aceituna-4](https://github.com/Aceituna-4). Every release will require manual approval before signing.

### Privacy

This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it.

ExtractLight has no telemetry, does not check for updates and sends no data. Everything is processed locally. Dependencies are only downloaded when building from source.

## Support the project

ExtractLight is free, with no ads or subscriptions. **Your support helps me spend time testing it on Windows 10 and 11, fixing bugs and maintaining it.**

As a thank-you, supporters on [Ko-fi](https://ko-fi.com/aceituna_4) can:

- appear in the thank-you section below (only if they want to);
- get priority when their issues are reviewed;
- try beta versions before they are released.

All features in stable releases are and will remain free.

### Thank you

No names here yet. Yours could be the first.

[![Support on Ko-fi](https://img.shields.io/badge/Ko--fi-Support%20ExtractLight-ff5e5b?style=for-the-badge&logo=ko-fi&logoColor=white)](https://ko-fi.com/aceituna_4)

## License

MIT. See [LICENSE](LICENSE).
