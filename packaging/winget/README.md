Generate the manifests from a published release instead of writing them by hand:

    wingetcreate new https://github.com/Aceituna-4/ExtractLight/releases/download/vX.Y.Z/ExtractLight-Setup.exe

Package identifier suggestion: `Aceituna4.ExtractLight`. The installer type is not
silent yet, so the manifest will need `InstallerType: exe` with the right switches once
a silent option exists.
