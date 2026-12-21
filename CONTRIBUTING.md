# Contributing to Local Sites

Use GitHub Issues for reproducible bugs and concrete feature requests. Use Discussions for setup questions and early ideas. For security issues, follow the private reporting instructions in the security policy. [Issues](https://github.com/yash-144/localsites/issues) · [Discussions](https://github.com/yash-144/localsites/discussions) · [Security policy](SECURITY.md)

## Set up a checkout

Fork this repository and create a branch from `main`. Install the Go version in [go.mod](go.mod), Node.js 24 with npm, and Python 3 for the launcher tests. On macOS, run `xcode-select --install` for the developer tools. On Windows, the desktop app uses the Microsoft Edge WebView2 Runtime.

Build the desktop frontend before running tests, since Go embeds the generated files.

```sh
npm ci --prefix cmd/desktop/frontend
npm run build --prefix cmd/desktop/frontend
go test -tags "desktop,production" ./...
```

On macOS, build and open the app with `sh scripts/build-macos.sh` and `open "bin/Local Sites.app"`.

On Windows, build both executables into the same folder and run the desktop app from PowerShell after building the frontend.

```powershell
New-Item -ItemType Directory -Force bin | Out-Null
$env:CGO_ENABLED = '0'
go build -o bin/localsites.exe ./cmd/localsites
go build -tags "desktop,production" -ldflags "-H windowsgui" -o "bin/Local Sites.exe" ./cmd/desktop
& ".\bin\Local Sites.exe"
```

The Windows installer build runs on macOS with NSIS installed. [Build instructions](README.md#build-it)

## Find the right code

| Path | What it owns |
| --- | --- |
| `cmd/desktop` | Desktop window, React frontend, and app settings |
| `cmd/localsites` | CLI commands and launcher entry point |
| `internal/localsites` | Project registry, process lifecycle, and launch page |
| `internal/routing` | Local `.start` DNS and HTTP routing |
| `internal/updates` | GitHub release lookup and update links |
| `packaging`, `scripts` | Installer assets, builds, and release tooling |

## Test your change

Set `LOCAL_SITES_DATA` to a fresh temporary folder and `LOCAL_SITES_PORT` to an unused port when starting a development launcher. This keeps your regular Local Sites projects out of the test. Use a disposable machine or VM to test installing or removing system-wide `.start` routing.

Run `gofmt` on changed Go files. For launcher changes, check startup, shutdown, and the project log. For UI changes, exercise the affected flow and include a screenshot when it helps explain the result.

## Open a pull request

Describe the problem, your change, and how you checked it. Include the OS and architecture you tested when behavior differs by platform. Link any related issue and leave build output and local project data out of the diff. GitHub Actions runs the build and tests on macOS and Windows.

Contributions are distributed under the project’s MIT License. [License](LICENSE) · [Code of conduct](CODE_OF_CONDUCT.md)
