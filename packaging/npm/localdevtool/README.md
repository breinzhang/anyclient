# LocalDevTool

Cross-platform desktop GUI for **S3**, **DynamoDB** and **Redis**, built with Go, Wails and Vue 3.
Point each service at AWS, LocalStack, DynamoDB Local, MinIO or any other compatible endpoint.

## Install

```sh
npm install -g __SCOPE__/localdevtool
localdevtool
```

Needs Node.js 18 or newer. The program for your platform is installed automatically as an
optional dependency; nothing is downloaded at install time and there is no install script.

| Package | Contents | Platform |
| --- | --- | --- |
| `__SCOPE__/localdevtool-darwin-arm64` | `LocalDevTool.app` (zip) | Apple Silicon macOS 12+ |
| `__SCOPE__/localdevtool-darwin-x64` | `LocalDevTool.app` (zip) | Intel macOS 12+ |
| `__SCOPE__/localdevtool-linux-x64` | executable | x86-64 Linux with GTK 4 and WebKitGTK 6.0 |
| `__SCOPE__/localdevtool-linux-arm64` | executable | arm64 Linux with GTK 4 and WebKitGTK 6.0 |
| `__SCOPE__/localdevtool-win32-x64` | `LocalDevTool.exe` | 64-bit Windows 10+ with WebView2 |
| `__SCOPE__/localdevtool-win32-arm64` | `LocalDevTool.exe` | Windows on ARM |

If your npm configuration disables optional dependencies, install the package for your platform
explicitly, for example `npm install -g __SCOPE__/localdevtool-darwin-arm64`.

## Runtime requirements

- **Windows**: the Edge WebView2 Runtime, preinstalled on Windows 11 and on updated Windows 10.
- **Linux**: `libgtk-4-1` and `libwebkitgtk-6.0-4` (Debian/Ubuntu) or `gtk4` and `webkitgtk6.0` (Fedora, Arch).

## Documentation

Features, connection setup and the configuration file are described in the
[repository README](__REPOSITORY_URL__#readme).
