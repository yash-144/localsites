# Local Sites (beta)

Local Sites starts a local web project when you visit its address. The desktop app and CLI share a launcher. The launcher stores imported projects in SQLite and keeps local startup logs.

## Install on a Mac

Local Sites needs macOS 13 or later, on Apple silicon or Intel.

**Disk image.** Download `LocalSites.dmg` from the [latest release](https://github.com/yash-144/localsites-downloads/releases/latest), open it, and drag Local Sites to Applications. The app isn't signed by Apple, so your Mac stops it the first time. Choose **Done**, then go to **System Settings > Privacy & Security** and choose **Open Anyway**.

**Terminal.** This installs the same app without that warning:

```sh
curl -fsSL https://github.com/yash-144/localsites-downloads/releases/latest/download/install.sh | sh
```

When you first open it, the app offers to set up `.start` addresses. To remove everything later, use **Settings > Uninstall Local Sites** or `localsites uninstall`.

## Install on Windows

Run `LocalSitesSetup.exe`. It isn't signed, so Windows warns you first: choose **More info**, then **Run anyway**. It installs just for you. The app asks for permission once, when you set up `.start` addresses. To remove it, go to **Settings > Apps > Installed apps**.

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

It tests and builds both apps, publishes them, then downloads them again to check. The website links to the latest release, so it offers the new version straight away without a change.

## Use it

Use **Import project** to choose a folder. Local Sites suggests an address, and a startup command and local URL when it finds them in `package.json`. Running projects sit large at the top of the window and everything else rests below. Open a project to see its log, change how it starts, restart it, or remove it. The launcher waits for the web URL to respond before redirecting.

The app offers to set up `.start` addresses the first time you open it, so typing `my-app.start` in any browser opens the project. macOS asks for your password once. Until then, projects open from the app, and the addresses it shows leave out the port they need.

Browsers search for a name with an ending they don't know, such as `my-app.start`, until they've visited it once. Local Sites opens each project in your default browser the first time, and from then on you can type just the name. In another browser, or after clearing your history, type `my-app.start/` with the slash once.

If the app says an older launcher is still running, choose **Restart launcher**. Running projects stop when it restarts.

The app and the launch page share one copy of Mona Sans, which is under the [SIL Open Font License](internal/localsites/launchui/mona-sans-LICENSE.txt).

The `localsites` command shares the same projects. Setting up addresses puts it on your PATH:

```sh
cd ~/Projects/my-app
localsites import
localsites start my-app
localsites logs my-app
localsites status
```

Run `localsites help` to see every command.

By default the project list and logs live in `~/Library/Application Support/Local Sites`. For development, set `LOCAL_SITES_DATA` to another folder and `LOCAL_SITES_PORT` to another port, for both the app and the command. That keeps test projects and login items separate from your own. To run the launcher in the foreground, use `localsites serve`.
