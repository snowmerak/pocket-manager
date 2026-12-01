# Pocket Manager

A desktop app for managing Tiiny devices, running inference, and searching files in Tiiny Vault. Pocket Manager is built with Wails 3, Go, React, Vite, Tailwind CSS 4, and shadcn/ui.

## Download

Choose the asset for your operating system and CPU from [GitHub Releases](https://github.com/snowmerak/pocket-manager/releases).

| Platform | amd64 (x64) | arm64 |
| --- | --- | --- |
| Windows | `pocket-manager-windows-amd64-installer.exe` | `pocket-manager-windows-arm64-installer.exe` |
| Linux | `pocket-manager-linux-amd64.tar.gz` | `pocket-manager-linux-arm64.tar.gz` |

On Windows, run the installer. Pocket Manager uses the Microsoft Edge WebView2 Runtime.

On Linux, extract the archive and run `./pocket-manager` from the extraction directory. The binary uses GTK 4 and WebKitGTK 6.0. On Ubuntu 24.04 and compatible Debian-based distributions, install the runtime libraries with `sudo apt install libgtk-4-1 libwebkitgtk-6.0-4`.

## Connect to Tiiny

Open **Device** and enter the Tiiny IP address, or install the [Tiiny CLI](https://dev.tiiny.ai/#/quickstart) and choose **Scan for devices** to discover devices over USB-C or the local network. Connect with the API key from TiinyOS or the device password. Pocket Manager keeps credentials in memory for the current connection and clears the session on disconnect.

- **Device** shows resource usage, storage, and active tasks. Supported devices can be restarted or shut down from the app.
- **Model** lets you browse and filter the store, import supported Hugging Face models, manage downloads, and load, unload, or delete installed models. The download queue shows progress and offers cancel, resume, or retry where supported.
- **Inference** runs streaming chat, OCR, image and video generation, Decision, embeddings, TTS, voice cloning, and speech recognition with compatible loaded models.
- **Vault** manages files and indexing, searches indexed content, and configures automatic summaries.
- **Statistics** shows weekly token usage and a breakdown by agent and model when the device provides usage data.
- **Settings** controls the theme, accent color, and interface language. Available languages are English, Korean, Japanese, and Simplified Chinese.

## Development

Use Go 1.26 or later, the Wails 3.0.0 CLI, and Node.js with npm (20.19+ on Node 20, or 22.12+). Windows requires WebView2, and building the installer also requires NSIS (`makensis` on `PATH`). On Ubuntu 24.04, install the Linux build dependencies with `sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev`.

```sh
git clone https://github.com/snowmerak/pocket-manager.git
cd pocket-manager
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
wails3 dev
```

Run `wails3 build` to produce `bin/pocket-manager.exe` on Windows or `bin/pocket-manager` on macOS and Linux. The Wails build installs the frontend dependencies and generates the Go bindings before compiling the frontend.

On Windows, run `wails3 task package ARCH=amd64` or `wails3 task package ARCH=arm64` to produce the matching installer in `bin/`.

Run `npx shadcn@latest add <component>` from `frontend/` to add more UI components.

## Release builds

Publish a GitHub Release or prerelease from a tag that contains the [Release builds workflow](.github/workflows/release.yml). GitHub Actions builds the tagged commit and attaches the four assets after all builds succeed.

To prepare assets before publishing an immutable release, push the tag, create a draft release using that tag, and run **Actions → Release builds → Run workflow** with the tag. Publish the draft after the assets appear. Leaving the tag field empty runs the build for the selected ref and stores the files as workflow artifacts.
