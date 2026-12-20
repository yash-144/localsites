# Local Sites

Local Sites starts a local web project when you visit its address. The desktop app and CLI share a launcher. The launcher stores imported projects in SQLite and keeps local startup logs.

## First macOS build

The development build uses `http://PROJECT.localhost:17380`. The port-free `.start` installer and the Windows launcher are still planned. This build keeps development traffic on loopback and leaves system DNS settings alone.

Build with the Go version in [go.mod](go.mod), npm, and the macOS developer tools:

```sh
sh scripts/build-macos.sh
```

Open `bin/Local Sites.app` from Finder or a terminal. The packaged app starts its bundled development launcher if one isn't running:

```sh
open "bin/Local Sites.app"
```

Use **Import project** to choose a folder, enter its foreground startup command, and enter its local HTTP address with a port such as `http://localhost:3000`. The Projects screen shows imported projects. Open a row to see its separate detail screen, open its local domain, stop it, or read its logs. The launcher waits for the web URL to respond before redirecting.

The CLI shares the same projects:

```sh
./bin/localsites list
./bin/localsites logs 1
./bin/localsites stop 1
./bin/localsites quit
```

By default the registry and logs live in `~/Library/Application Support/Local Sites`. Set `LOCAL_SITES_DATA` for an isolated development run and use the same value for both the launcher and client. Set `LOCAL_SITES_PORT` on the launcher to use a different development port. To run the launcher in the foreground, use `./bin/localsites serve`. The [HTML design draft](design/local-sites.html) remains a reference and uses sample data.
