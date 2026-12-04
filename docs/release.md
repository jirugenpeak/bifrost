# Building Bifrost releases

The initial package targets are Apple Silicon Macs and x64 Windows PCs. GitHub Actions builds and tests on macOS 15 and the Windows hosted runner. Use the [setup guide](setup.md) for system permissions, network requirements, and troubleshooting. The [two-laptop checklist](testing.md) covers behavior that a CI runner cannot verify.

## Create a preview

Successful CI runs attach the unsigned Mac and Windows ZIPs under **Artifacts**. Download both from the same run when testing two laptops together.

Build an unsigned preview from a clean checkout on each platform. The archives go into `dist/` and contain a double-clickable desktop app, command-line entry point, documentation, license, and login installer. Extract the full archive first. Open `Bifrost.exe` on Windows or `Bifrost.app` on the Mac.

```sh
./scripts/package-mac.sh preview
```

```powershell
.\scripts\package-windows.ps1 -Mode Preview
```

## Create signed release archives

On a Mac with full Xcode installed, use a **Developer ID Application** signing identity available in the keychain and a configured `notarytool` keychain profile. The script verifies the signature and waits for Apple to accept the archive. [Apple signing and notarization guide](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution/)

```sh
BIFROST_MAC_SIGN_IDENTITY='Developer ID Application: your signing identity' \
BIFROST_NOTARY_PROFILE='your-notary-profile' \
./scripts/package-mac.sh release
```

On Windows, use an Authenticode code-signing certificate accessible to the signing machine and SignTool from the Windows SDK. Set the thumbprint and the RFC 3161 timestamp URL your provider supplies. Pass `-SignTool` with its executable path if it’s outside `PATH`. [Microsoft SignTool reference](https://learn.microsoft.com/en-us/windows/win32/seccrypto/signtool)

```powershell
$env:BIFROST_WINDOWS_SIGN_THUMBPRINT = 'YOUR_CERTIFICATE_THUMBPRINT'
$env:BIFROST_TIMESTAMP_URL = 'YOUR_PROVIDER_TIMESTAMP_URL'
.\scripts\package-windows.ps1 -Mode Release
```

Before publishing, extract both signed archives on test machines. Check that the binaries launch, that permissions can be configured on fresh accounts, and that the two-laptop checklist passes with the exact builds being released.
