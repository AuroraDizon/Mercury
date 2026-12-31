<p align="center"><img src="docs/screenshots/logo.png" width="180" alt="Mercury's logo: a silver planet inside the golden symbol for Mercury"></p>

# Mercury

**A starry terminal and file manager for your server, on Windows.** Sign in over SSH, type on one
side, and drag files between your PC and the server on the other. One small program, no installer,
and nothing to set up on the server.

Mercury is named after the messenger of the gods, because carrying things back and forth is his job.
It's part of the [Nox Requiem solar system](https://nox-requiem.github.io) of apps, next to
[Sol Light](https://github.com/AuroraDizon/SolLight), the sun.

> **Public beta.** Mercury works, but it's new. Expect rough edges, and please
> [report what you find](#reporting-problems).

![Mercury with a terminal on the left, and the PC's and the server's files on the right, under falling stars](docs/screenshots/mercury.jpg)

## A look around

| | |
|---|---|
| ![The start screen with four servers](docs/screenshots/start.jpg) | ![Three pictures picked, ready to copy to the server](docs/screenshots/files.jpg) |
| **Where to?** All your servers, one click away | **Files** Your PC and your server, next to each other |
| ![A terminal filling the window](docs/screenshots/terminal.jpg) | ![The settings, with ten color skies](docs/screenshots/make-it-yours.jpg) |
| **Terminal** With the stars drifting behind it | **Make it yours** Skies, accents, glass and lettering |

**Pop out either half.** The terminal and the files can each have their own window, so they fit on
two screens. Close one and it slides back in. Your shell keeps running the whole time.

![The terminal and the files, each in its own window](docs/screenshots/popped-out.jpg)

**Ten skies to choose from:** the sun, all eight planets, and Pluto too. Or mix your own colors.

![All ten color skies](docs/screenshots/skies.jpg)

**Edit files right on the server.** Double-click a text file, change it, save it.

![Editing an observatory's settings file](docs/screenshots/editor.jpg)

<sub>Everything in these pictures is made up: the server, the files and the astronomer.</sub>

## What's in it

**Terminal**
- As many terminals and servers as you like, in tabs
- Full color, find, clickable links, copy and paste the way Windows does it
- Asks before pasting several lines at once
- If the connection drops, one press signs you back in
- PowerShell on your own PC too, beside a server's terminals or in a tab of its own

**Files**
- Your PC and your server side by side, or one above the other
- Copy and move by dragging or with F5 and F6, with progress and a stop button
- New folder, rename, delete, permissions, hidden files, filter and favorite folders
- Edit text files in Mercury, or in your favorite PC program. Saving there sends them back.
- "Terminal here" opens a terminal in the folder you're looking at

**Looks**
- Glass panes over a night sky, with stars that twinkle and now and then a falling star
- A star button that turns the stars off
- Ten skies, accent colors, your own colors, terminal color schemes, fonts and sizes

**Signing in**
- Password, key file (OpenSSH or PuTTY's `.ppk`), or the Windows SSH agent
- Brings in the servers you already have in WinSCP, PuTTY or your SSH config
- Shows a server's fingerprint the first time, and warns you if it ever changes

## Download

Get the newest **Mercury for Windows** from the
[Releases page](https://github.com/AuroraDizon/Mercury/releases).

You need 64-bit Windows 10 or 11 with Microsoft Edge (Windows comes with it) or Google Chrome.

**Windows will warn you** that the app is from an unknown publisher ("Windows protected your PC").
That's because Mercury isn't signed with a paid certificate, not because something is wrong. Press
**More info**, then **Run anyway**. Some antivirus programs are also wary of new programs written in
Go. All the source code is here if you'd like to check it or build it yourself.

## Getting started

1. Unzip the download somewhere it can stay, and double-click `Mercury.exe`.
2. Press **Add a server**, or **Bring in servers from WinSCP or PuTTY**.
3. The first time, Mercury shows the server's fingerprint. If it's your own server on your own
   network, press **Trust and connect**.

The server only needs SSH with file transfer (SFTP), which nearly every Linux server already has.

| Keys | |
|---|---|
| `F5` `F6` `F7` | Copy, move, new folder |
| `F2` `Del` | Rename, delete |
| `Ctrl+Shift+T` | Another terminal |
| `Ctrl+Shift+F` | Find in the terminal |
| `Ctrl` `+` / `Ctrl` `-` | Bigger or smaller lettering |

Deleting on your PC uses the Recycle Bin. **Deleting on a server is for good**, so Mercury asks first.

**Updates:** Mercury checks this project's releases now and then, and tells you when there's a new
version. One click installs it. You can turn the check off in the settings.

## Privacy

Mercury talks to your servers, and to GitHub to look for new versions. That's all: no accounts, no
ads, no tracking. Passwords are only saved if you tick the box, and then they're locked to your
Windows account. There's more in [SECURITY.md](SECURITY.md).

## Known problems in the beta

- **Not signed on Windows**, so Windows warns on first start (see [Download](#download)).
- **Windows only** for now, and **English only**.
- **No jump hosts or port forwarding** yet.

## Reporting problems

- **On GitHub:** [open an issue](https://github.com/AuroraDizon/Mercury/issues). Say which version
  (at the bottom of the settings) and what you did just before.
- **Chat with us** on [Discord](https://discord.gg/v7X4qz9tAx).
- **Security problems:** please don't post them in public. See [SECURITY.md](SECURITY.md).

## Building from source

Needs Go 1.27.5 or newer. The window's pages in `web/` are built into the program.

```sh
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui" -o Mercury.exe .
go test .
```

It also builds on Linux, for trying things out in an ordinary browser:
`go run . -no-window -data /tmp/mercury` prints an address that works once.

| | |
|---|---|
| `main.go`, `web.go` | Starting up, and the little web server only this PC can reach |
| `ssh.go`, `files.go`, `jobs.go`, `open.go` | Signing in, terminals, files, copying, editing in a PC program |
| `local.go`, `pty_windows.go` | PowerShell on this PC |
| `store.go`, `servers.go` | What's saved, and bringing in servers from other programs |
| `update.go` | One-click updates |
| `pins_windows.go` | The logo on the taskbar button, and repairing shortcuts to an older copy |
| `win_windows.go`, `win_other.go` | Everything asked of Windows, and stand-ins for other systems |
| `web/` | The window: `look.js` colors, `sky.js` stars, `term.js`, `files.js`, `app.js` |

The version is `appVersion` in `main.go`. After changing it or the icon, run
`python3 tools/winres.py mercury.ico 1.1.1`. After changing `icon.png` or
`icon-small.svg` (the simpler one for small sizes), first run
`node tools/icon.js && python3 tools/ico.py && python3 tools/icofix.py mercury.ico` (needs Playwright). After adding a library, run
`tools/licenses.sh`.

## Making your own version

Mercury is MIT licensed, so you're welcome to fork it, change it and share your version. For one-click
updates from your own releases:

1. `go run ./tools/signrelease -newkey update.key` makes a key and prints its public half. Keep
   `update.key` private and backed up.
2. Put your repository and the public half at the top of `update.go`.
3. For each release, run `go run ./tools/signrelease -key update.key -version 1.1.1 -out release Mercury.exe`
   and add `Mercury.exe`, `Mercury-update.json` and `Mercury-update.json.sig` to a release tagged
   `v1.1.1`. Releases marked "pre-release" aren't seen.

Pull requests are welcome too. Small, focused changes are the easiest to look at.

## License

MIT, by Nox Requiem. See [LICENSE](LICENSE). Mercury is built on [xterm.js](https://xtermjs.org),
[Go's SSH library](https://pkg.go.dev/golang.org/x/crypto/ssh), [pkg/sftp](https://github.com/pkg/sftp)
and others, which keep their own licenses, as do the fonts: [web/licenses.txt](web/licenses.txt).
