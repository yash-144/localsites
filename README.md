<img src="packaging/mac/icon.png" alt="Local Sites logo" width="88" height="88">

# Local Sites (beta)

[![CI](https://github.com/yash-144/localsites/actions/workflows/ci.yml/badge.svg)](https://github.com/yash-144/localsites/actions/workflows/ci.yml)
[![MIT License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Local Sites starts a local web project when you visit its address. The desktop app uses a background launcher that stores imported projects in SQLite and keeps local startup logs.

[Website](https://localsites.yashgoel.tech) · [Releases](https://github.com/yash-144/localsites/releases/latest) · [Contributing](CONTRIBUTING.md) · [Support](SUPPORT.md)

## Install on a Mac

Local Sites needs macOS 13 or later, on Apple silicon or Intel.

Download `LocalSites.dmg`, open it, and drag Local Sites to Applications. Open the copy there. This beta isn’t notarized. If macOS can’t verify the developer, review Apple’s guidance before deciding whether to open it. [Download for Mac](https://github.com/yash-144/localsites/releases/latest/download/LocalSites.dmg) · [Apple’s guidance](https://support.apple.com/en-us/102445)

You can also install the same desktop app from Terminal. Review [the installer](https://localsites.yashgoel.tech/install.sh) before running it.

```sh
curl -fsSL https://localsites.yashgoel.tech/install.sh | sh
```

When you first open it, the app offers to set up `.start` addresses. To remove everything later, use **Settings > Uninstall Local Sites**.

## Install on Windows

Download `LocalSitesSetup.exe` for 64-bit Windows 10 or 11. This beta is unsigned. If Windows warns you, verify the source before continuing. Save your work before updating because the installer stops running projects. Setup installs for your account only. The app asks for permission once, when you set up `.start` addresses. To remove it, go to **Settings > Apps > Installed apps**. [Download for Windows](https://github.com/yash-144/localsites/releases/latest/download/LocalSitesSetup.exe)

## Command line

Both desktop installers include the `localsites` command. It shares the desktop app’s projects, logs, and launcher. You can use it while the app window is closed.

On Mac, add the app’s command directory to your shell’s PATH. Use `$HOME/Applications` in the path if the Terminal installer put the app there.

```sh
export PATH="/Applications/Local Sites.app/Contents/Resources:$PATH"
localsites --help
```

On Windows, run this in PowerShell.

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\Local Sites;$env:Path"
localsites --help
```

These examples set PATH for the current terminal. For future sessions, add the Mac line to your shell profile or add the Windows folder to your user PATH in **Edit environment variables for your account**.

From your project folder, run the commands below.

```sh
localsites import
localsites list
localsites open my-app
localsites logs my-app
```

Use the slug, address, or numeric ID reported by `list`. If import cannot detect the startup command or URL, supply them with `localsites import --command "npm run dev" --url http://localhost:3000`. Stop a project before editing or removing it. For example, run `localsites stop my-app` followed by `localsites edit my-app --url http://localhost:5173`. Removing a project leaves its folder on disk.

Run `localsites setup` if you want `.start` addresses and a launcher that starts at sign-in. It can ask for administrator permission. Without setup, `localsites open` uses the project’s `.localhost` address.

## Build it

You need the Go version in [go.mod](go.mod), Node.js, and the macOS developer tools.

```sh
sh scripts/build-macos.sh
open "bin/Local Sites.app"
```

The Windows installer is built on a Mac too, with `sh scripts/build-windows.sh`. It needs NSIS: `brew install makensis`.

## Publish a release

Installers, checksums, and release notes are published from the source repository. [GitHub Releases](https://github.com/yash-144/localsites/releases)

1. Update `VERSION`, then commit and push the release changes to `main`.
2. Run the release script with the GitHub CLI signed in.

```sh
sh scripts/release.sh
```

The script tests and builds both apps, publishes them, then verifies the public downloads. Use `sh scripts/release.sh --build-only` to build and verify locally. After the release is public, copy `dist/install.sh` to `public/install.sh` in the website repository and update `releaseVersion` there in the same change.

## Use it

Use **Import project** to choose a folder. Local Sites suggests an address, and a startup command and local URL when it finds them in `package.json`. Running projects sit large at the top of the window and everything else rests below. Open a project to see its log, change how it starts, restart it, or remove it. The launcher waits for the web URL to respond before redirecting.

The app offers to set up `.start` addresses the first time you open it, so typing `my-app.start` in any browser opens the project. macOS asks for your password once. Until then, projects open from the app, and the addresses it shows leave out the port they need.

Browsers search for a name with an ending they don't know, such as `my-app.start`, until they've visited it once. Local Sites opens each project in your default browser the first time, and from then on you can type just the name. In another browser, or after clearing your history, type `my-app.start/` with the slash once.

If the app says an older launcher is still running, choose **Restart launcher**. Running projects stop when it restarts.

Open **Settings > About Local Sites** for the installed version, release notes, and **Check for updates**. When a newer release is available, **Download update** opens the installer for your platform in your browser. Quit Local Sites before replacing the Mac app, or save your work before running the Windows installer. Your project data stays in place.

## Test locally

Set `LOCAL_SITES_DATA` and `LOCAL_SITES_PORT` to a temporary folder and a different port when testing the launcher. The default data directory on Mac is `~/Library/Application Support/Local Sites`.

On a Mac with a local release in `dist`, test the installer without touching your installed app or setting up addresses.

```sh
sh scripts/test-install.sh
```

## License

Local Sites is available under the MIT License. The bundled Mona Sans font is available under the SIL Open Font License. Builds include both license texts and notices for linked Go and bundled JavaScript dependencies in the `Licenses` directory. [MIT License](LICENSE) · [Mona Sans license](internal/localsites/launchui/mona-sans-LICENSE.txt)

Follow the Code of Conduct when contributing and the security policy for private vulnerability reports. [Code of Conduct](CODE_OF_CONDUCT.md) · [Security policy](SECURITY.md)
