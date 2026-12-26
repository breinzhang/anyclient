# anyclient

Desktop GUI for **S3**, **DynamoDB**, **Redis**, and **MySQL / AWS Aurora**, built with Go, Wails and Vue 3.
Point each service at AWS, LocalStack, DynamoDB Local, MinIO or any other compatible endpoint.

## Install

```sh
npm install -g __SCOPE__/anyclient
anyclient
```

Needs Node.js 18 or newer. The program for your platform is installed automatically as an
optional dependency; nothing is downloaded at install time and there is no install script.

| Package | Contents | Platform |
| --- | --- | --- |
| `__SCOPE__/anyclient-darwin-arm64` | `anyclient.app` (zip) | Apple Silicon (M-series) macOS 12+ |
| `__SCOPE__/anyclient-win32-x64` | `anyclient.exe` | 64-bit Windows 10+ (amd64) with WebView2 |

If your npm configuration disables optional dependencies, install the package for your platform
explicitly, for example `npm install -g __SCOPE__/anyclient-darwin-arm64`.

## Runtime requirements

- **Windows**: the Edge WebView2 Runtime, preinstalled on Windows 11 and on updated Windows 10.

## Documentation

Features, connection setup and the configuration file are described in the
[repository README](__REPOSITORY_URL__#readme).
