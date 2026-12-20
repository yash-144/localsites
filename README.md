# Local Sites (beta)

Local Sites starts a local web project when you visit its address. The desktop app uses a background launcher that stores imported projects in SQLite and keeps local startup logs.

## Install on a Mac

Local Sites needs macOS 13 or later, on Apple silicon or Intel.

Download `LocalSites.dmg` from the [release page](https://github.com/yash-144/localsites-downloads/releases/latest). Open it, drag Local Sites to Applications and open the copy there. This beta isn’t notarized. If macOS can’t verify the developer, [review Apple’s guidance](https://support.apple.com/en-us/102445) before deciding whether to open it.

You can also install the same desktop app from Terminal. Review [the installer](https://localsites.yashgoel.tech/install.sh) before running it.

```sh
curl -fsSL https://localsites.yashgoel.tech/install.sh | sh
```

When you first open it, the app offers to set up `.start` addresses. To remove everything later, use **Settings > Uninstall Local Sites**.

## Install on Windows

Download `LocalSitesSetup.exe` for 64-bit Windows 10 or 11. This beta is unsigned. If Windows warns you, verify the source before continuing. Save your work before updating because the installer stops running projects. Setup installs for your account only. The app asks for permission once, when you set up `.start` addresses. To remove it, go to **Settings > Apps > Installed apps**.

## Build it

You need the Go version in [go.mod](go.mod), Node.js, and the macOS developer tools.

```sh
sh scripts/build-macos.sh
open "bin/Local Sites.app"
```

The Windows installer is built on a Mac too, with `sh scripts/build-windows.sh`. It needs NSIS: `brew install makensis`.

## Publish a release

The code is private, so releases go to a public repository that holds only the install files: [localsites-downloads](https://github.com/yash-144/localsites-downloads).

1. Change the number in `VERSION`, such as `0.1.0-beta.4`, and commit it.
2. Run this with the GitHub command line tool signed in:

```sh
sh scripts/release.sh
```

It tests and builds both apps, publishes them, then downloads them again to check. The website pins downloads to a release. After verifying the new files, copy the version-pinned `dist/install.sh` to `public/install.sh` in the website repository and update `releaseVersion` there in the same change.

## Use it

Use **Import project** to choose a folder. Local Sites suggests an address, and a startup command and local URL when it finds them in `package.json`. Running projects sit large at the top of the window and everything else rests below. Open a project to see its log, change how it starts, restart it, or remove it. The launcher waits for the web URL to respond before redirecting.

The app offers to set up `.start` addresses the first time you open it, so typing `my-app.start` in any browser opens the project. macOS asks for your password once. Until then, projects open from the app, and the addresses it shows leave out the port they need.

Browsers search for a name with an ending they don't know, such as `my-app.start`, until they've visited it once. Local Sites opens each project in your default browser the first time, and from then on you can type just the name. In another browser, or after clearing your history, type `my-app.start/` with the slash once.

If the app says an older launcher is still running, choose **Restart launcher**. Running projects stop when it restarts.

Open **Settings > About Local Sites** for the installed version, release notes, and **Check for updates**. When a newer release is available, **Download update** opens the installer for your platform in your browser. Quit Local Sites before replacing the Mac app, or save your work before running the Windows installer. Your project data stays in place.

The app and the launch page share one copy of Mona Sans, which is under the [SIL Open Font License](internal/localsites/launchui/mona-sans-LICENSE.txt).

## Test locally

The launcher bundled with the desktop app is also used by the installer. A standalone CLI is still in development. Setup does not create a new command on your PATH.

Set `LOCAL_SITES_DATA` and `LOCAL_SITES_PORT` to a temporary folder and a different port when testing the launcher. The default data directory on Mac is `~/Library/Application Support/Local Sites`.

On a Mac with a local release in `dist`, test the installer without touching your installed app or setting up addresses.

```sh
sh scripts/test-install.sh
```
