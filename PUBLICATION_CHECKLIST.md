# ExtractLight pre-release checklist

This folder holds source code prepared for a validation build. It should not be announced as a stable release until the following tests are done on real Windows.

## Release blockers

- [x] Choose and add a project license: MIT (`LICENSE`). Review dependency licenses before publishing.
- [ ] Run `go mod tidy`, review `go.mod` and `go.sum` and confirm dependency licenses.
- [ ] Build the installer on Windows 10 and 11 x64 with Go 1.25.5 or later; check that `ExtractLight-Setup.exe` contains `RT_GROUP_ICON` and that Windows shows the icon on the EXE.
- [ ] Install, check the six submenu actions (each running its mode and destination) and uninstall; confirm no old keys remain in `HKCU\Software\Classes\SystemFileAssociations\<ext>\shell`.
- [ ] Upgrade from 1.5.3 with the destructive warning already accepted: the warning must not appear again, the old `aqui`/`carpeta`/`elegir` keys must disappear and the new actions must work.
- [ ] Test the ten interface languages, the automatic detection and the language switch from the installed app; confirm the context menu is rewritten to the new language and the choice survives a restart.
- [ ] Test the in-app converter from the installed app: RAR (including multipart), ZIP, 7z, TAR and compressed TAR to ZIP, 7z, TAR and TAR.GZ; the original stays unchanged.
- [ ] Test converter destinations and failures: suggested name next to the source, a custom folder and name, overwrite confirmation (both answers), no partial output after cancel or failure, and the previous file kept when an overwrite fails.
- [ ] Test converter passwords and the command line: encrypted RAR with wrong and right passwords, Unicode names, `ExtractLight.exe convert <source> <output>`, an existing output and an unsupported output extension.
- [ ] Confirm behavior in the Windows 11 compact menu and in "Show more options".
- [ ] Test the advertised ZIP, RAR, multipart RAR, 7z, TAR and compressed stream formats.
- [ ] Test encrypted files, wrong passwords, Unicode names, long paths and batches of several files.
- [ ] Verify with hashes that original archives stay byte-for-byte intact after success, cancel and error.
- [ ] Test destinations with existing files (must not be overwritten), limited permissions, low space and links/junctions.
- [ ] Check the native picker on real Windows: cancelling neither extracts nor asks for confirmation; choosing a folder extracts there.
- [ ] Test the three destructive modes: the first-time warning appears, "No" leaves the original untouched, and on NTFS space is freed progressively (measure free space during extraction). Also test on a FAT/exFAT disk.
- [ ] Test a destructive extraction that collides with existing files at the destination: the original may be partially consumed (known limitation below).
- [ ] Check that the main item and the six actions show the embedded icon, plus the separator and labels.
- [ ] Review cancellation behavior and cleanup of partially extracted files.
- [ ] Code-sign the installer and executable before wide distribution.
- [ ] Define a support channel and a vulnerability reporting policy.

## Known limitations

- The integration uses static per-user registry verbs. Windows 11 may group them under "Show more options" depending on the Explorer version.
- The installer is built for Windows x64; there is no ARM64 package.
- In destructive extraction, if an output file already exists, extraction stops with an error (nothing is overwritten) but the original may already be partly consumed: collisions are not checked in advance.
- Earlier releases were verified with cross-compilation and Linux tests using a stand-in for the extraction engine. The real engine and the Explorer integration were not tested then.
- The packaged `go.sum` is incomplete; `build_windows.bat` and CI run `go mod tidy` to complete it.
