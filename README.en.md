<p align="center"><img src="assets/app-icon.png" width="108" alt="AppProxy"></p>

# AppProxy — Per-app proxy for Windows

**Native Go / Win32 desktop app · v0.5.1**

[简体中文](README.md) · English

[Download from GitHub](https://github.com/870561859/AppProxy/releases/download/v0.5.1/AppProxyGo-0.5.1-x64.zip) · [Download from Gitee](https://gitee.com/mrxieen/app-proxy/releases/tag/v0.5.1) · [Changelog](CHANGELOG.md)

Route selected Windows applications and their child processes through an existing SOCKS5 proxy. AppProxy is useful when you want applications such as ChatGPT, Codex, VS Code or a browser to use a proxy while keeping the Windows system proxy and your upstream client's TUN mode disabled.

![AppProxy v0.5.1: persistent application rules and live traffic trends](docs/images/app-screenshot.png)

Actual user-provided screenshot showing persistent rules for ChatGPT.exe and Code.exe, connection statistics and upload/download trends.

## Quick start

1. Use Windows 10/11 x64 and an existing SOCKS5 service. A client with a mixed SOCKS5/HTTP port can be used; a pure HTTP proxy port is not supported. AppProxy does not provide proxy nodes.
2. Download and extract the complete Windows ZIP, then run `AppProxyGo.exe`. Starting the proxy requires administrator privileges. Keep `WinDivert.dll` and `WinDivert64.sys` beside the executable.
3. In the application page, add a running process or select an EXE. Rules use the full executable path by default and remain valid when the application restarts with a new PID. Select the temporary-process option only when you want a rule for the current process instance.
4. Open proxy settings and enter your SOCKS5 endpoint, for example `127.0.0.1:7890`, then start the proxy. Trigger a new connection in the target application and check statistics and logs.
5. Closing the window minimizes it to the system tray. Use the tray menu to stop the proxy or exit.

The [illustrated quick-start example](docs/QUICK_START.md) and [full user guide](docs/USER_GUIDE.md) are currently in Chinese.

## Features and scope

- EXE-path and temporary PID rules with child-process tracking.
- Process-tree and flat-list views, search, aligned PID columns and rule status.
- IPv4 TCP connection redirection to SOCKS5, with optional username/password authentication.
- Optional visible TLS SNI recognition so the upstream proxy can resolve the destination hostname.
- Connection and traffic counters, lightweight one-second trend sampling, diagnostics and reconnecting existing matching connections after confirmation.
- Native Win32 UI and system-tray lifecycle, with no Electron or .NET runtime requirement.

Current scope is local IPv4 TCP traffic. UDP/QUIC, IPv6, standalone DNS requests and connections established before proxy startup have limitations. Remote SSH workloads run on the remote machine and cannot be redirected by this local Windows application. Moving an application to a different installation path requires updating its rule.

## Build and contribute

Go 1.24 or later on Windows is required. Run `scripts/build.ps1`; it downloads and verifies the pinned WinDivert archives. With both archives already in `vendor`, use `scripts/build.ps1 -Offline`.

The GUI and CLI share the same Go proxy engine. See [architecture](docs/ARCHITECTURE.md), [build and test instructions](docs/BUILD_AND_TEST.md) and [contribution guidelines](CONTRIBUTING.md). A Windows CI workflow runs tests, vet and GUI/CLI builds.

Report bugs through [GitHub Issues](https://github.com/870561859/AppProxy/issues/new/choose) or [Gitee Issues](https://gitee.com/mrxieen/app-proxy/issues), including version, OS, reproduction steps and relevant redacted logs.

## License

Project code and original visual assets use the [MIT license](LICENSE). WinDivert 2.2.2 is distributed under its upstream LGPL v3 option; releases include its license and corresponding source. See [third-party notices](THIRD_PARTY_NOTICES.md).

If AppProxy helps you, a Star and a short description of your use case are appreciated.
