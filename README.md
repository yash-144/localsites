# Local Sites

Local Sites starts a local web project when you visit its address. The desktop app and CLI share a launcher. The launcher stores imported projects in SQLite and keeps local startup logs.

## Install on a Mac

Local Sites needs macOS 13 or later, on Apple silicon or Intel.

**Disk image.** Download `LocalSites.dmg` from the [latest release](https://github.com/yash-144/localsites/releases/latest), open it, and drag Local Sites to Applications. The app isn't signed by Apple, so your Mac stops it the first time. Choose **Done**, then go to **System Settings > Privacy & Security** and choose **Open Anyway**.

**Terminal.** This installs the same app without that warning:

```sh
curl -fsSL https://github.com/yash-144/localsites/releases/latest/download/install.sh | sh
```

When you first open it, the app offers to set up `.start` addresses. To remove everything later, use **Settings > Uninstall Local Sites** or `localsites uninstall`.

Windows isn't supported yet. The code compiles there but hasn't been run, and `.start` addresses are Mac only.

## Build it

You need the Go version in [go.mod](go.mod), Node.js, and the macOS developer tools.

```sh
sh scripts/build-macos.sh
open "bin/Local Sites.app"
```

To publish a release, run `sh scripts/build-macos.sh --release`. It builds for both chip types. Upload the four files it puts in `dist` to a GitHub release.

## Use it

Use **Import project** to choose a folder. Local Sites suggests an address, and a startup command and local URL when it finds them in `package.json`. Running projects sit large at the top of the window and everything else rests below. Open a project to see its log, change how it starts, restart it, or remove it. The launcher waits for the web URL to respond before redirecting.

The app offers to set up `.start` addresses the first time you open it, so typing `shop.start` in any browser opens the project. macOS asks for your password once. Until then, projects open from the app, and the addresses it shows leave out the port they need.

If the app says an older launcher is still running, choose **Restart launcher**. Running projects stop when it restarts.

The app and the launch page share one copy of Mona Sans, which is under the [SIL Open Font License](internal/localsites/launchui/mona-sans-LICENSE.txt).

The `localsites` command shares the same projects. Setting up addresses puts it on your PATH:

```sh
cd ~/Projects/shop
localsites import
localsites start shop
localsites logs shop
localsites status
```

Run `localsites help` to see every command.

By default the project list and logs live in `~/Library/Application Support/Local Sites`. For development, set `LOCAL_SITES_DATA` to another folder and `LOCAL_SITES_PORT` to another port, for both the app and the command. That keeps test projects and login items separate from your own. To run the launcher in the foreground, use `localsites serve`.
