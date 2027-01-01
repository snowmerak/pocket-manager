# Pocket Manager

A desktop app for managing a Tiiny device from Windows or Linux. Browse and install models, run inference on the device, and search your Tiiny Vault files.

## Install

Choose the file that matches your operating system and CPU. [Download the latest release](https://github.com/snowmerak/pocket-manager/releases/latest)

| Platform | amd64 (x64) | arm64 |
| --- | --- | --- |
| Windows | `pocket-manager-windows-amd64-installer.exe` | `pocket-manager-windows-arm64-installer.exe` |
| Linux | `pocket-manager-linux-amd64.tar.gz` | `pocket-manager-linux-arm64.tar.gz` |

**Windows.** Run the installer and open Pocket Manager. The app uses the Microsoft Edge WebView2 Runtime.

**Linux.** On Ubuntu 24.04, install the GTK 4 and WebKitGTK 6.0 runtime libraries, then extract and run the app. The example uses the amd64 archive. Use the arm64 filename on an ARM system.

```sh
sudo apt install libgtk-4-1 libwebkitgtk-6.0-4
tar -xzf pocket-manager-linux-amd64.tar.gz
./pocket-manager
```

## Connect to Tiiny

1. Connect the Tiiny over USB-C, your local network, or Tailscale.
2. In **Device → Direct connection**, enter the Tiiny IP address or hostname. With Tailscale MagicDNS, use the device name or its full `.ts.net` hostname. For local discovery, install the Tiiny CLI, select **Scan for devices**, and select the discovered device. [Tiiny SDK quickstart](https://dev.tiiny.ai/#/quickstart) · [Tailscale MagicDNS](https://tailscale.com/docs/features/magicdns)
3. Choose **API key** or **Password**, enter the key from TiinyOS or the device password, and select **Connect**. The header shows the device name and connection address.

Pocket Manager keeps credentials in memory for the current session. If a password login returns an API key, use **Device → Show API key** to view or copy it.

On Windows and Linux desktops with a system tray, closing the window keeps Pocket Manager and its device session running in the background. Click the Pocket Manager tray icon or choose **Open window** from its menu to return to the same window. Choose **Quit Pocket Manager** from the tray menu to exit the app.

## Download, load, and run a model

1. Open **Model → Store**. Search by name or select model types, then click **Download**. Use **Import model** for compatible Hugging Face repositories.
2. Open **Model → Download** to track progress. The device's reported state determines whether you can cancel, resume a paused download, or retry a failed one.
3. Open **Model → Downloaded** and select **Load**. This tab also shows the installed size when the device reports it and offers **Delete** for unloaded models. To delete a loaded model, unload it from **Model → Loaded** first.
4. Open **Inference**, pick a mode, and select a compatible loaded model. To try streaming chat, load a text-generation model, choose **Chat**, and send a message.

Use the model type checkboxes in **Store**, **Download**, and **Downloaded** to select multiple types.

Inference also supports OCR, image and video generation, Decision, embeddings, text-to-speech, voice cloning, and automatic speech recognition (ASR).

### Call inference from a terminal

Open **Inference → API guide** and select **cURL**, **PowerShell**, **Bash**, or **Python**. The examples use the connected IP and the model selected for the current inference mode. Set `TIINY_API_KEY` in your terminal before running the example. For OCR, voice cloning, and ASR, put the input file named by the example in your working directory.

To check a direct connection and list currently loaded OpenAI-compatible models, run the following in Bash or Git Bash with cURL 8.3 or later. Replace `192.168.219.119` with your Tiiny's IP address or hostname. An empty `data` list means the request succeeded and the endpoint has no loaded models to list.

```bash
curl --fail-with-body --silent --show-error --noproxy '*' --max-time 10 \
  --variable '%TIINY_API_KEY' \
  --expand-header 'Authorization: Bearer {{TIINY_API_KEY}}' \
  'http://192.168.219.119/v1/models'
```

## Vault, usage, and settings

- **Vault.** Load a compatible embedding model, upload a file under **Files**, and request indexing. Once the file is indexed, open **Semantic search** to find relevant passages. Use **Automatic summaries** to configure the chat summary model and start time.
- **Device.** Check resource usage, storage breakdown, and active inference tasks. Use **Restart device** or **Shut down device** on supported connections.
- **Statistics.** Browse weekly token usage by model and agent when the device provides usage data.
- **Settings.** Choose light or dark mode, a pastel accent color, and an interface language. The app supports English, Korean, Japanese, and Simplified Chinese.

## Device management

| Where | What you can do |
| --- | --- |
| **Device → Overview** | Interrupt inference for one model or across the device. **Interrupt all tasks** also affects inference requested by other apps and agents. |
| **Device → Network and firmware** | Scan for Wi-Fi networks and manage the device's connection. When the firmware service is available, check for updates, prepare a download, install once its status is **Ready to install**, and restart if prompted. |
| **Device → Account** | Change the username or password and manage the recovery email. Reconnect with the new password after changing it. |
| **Device → Direct connection** | Set up an unactivated device over USB-C or reset its password using a linked recovery email. |

## Build from source

Pocket Manager uses Wails 3, Go, React, Vite, Tailwind CSS, and shadcn/ui. Install Go 1.26 or later and Node.js with npm (20.19+ on Node 20, or 22.12+). On Windows, use WebView2 and install NSIS with `makensis` on `PATH` if you plan to package the installer. On Ubuntu 24.04, install `build-essential`, `pkg-config`, `libgtk-4-dev`, and `libwebkitgtk-6.0-dev`.

```sh
git clone https://github.com/snowmerak/pocket-manager.git
cd pocket-manager
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
wails3 dev
```

Run `wails3 task build` to produce `bin/pocket-manager.exe` on Windows or `bin/pocket-manager` on Linux. The build installs frontend dependencies and generates the Go bindings. Run `go test ./...` to check the Go packages after the frontend has been built.

On Windows, run `wails3 task package ARCH=amd64` or `wails3 task package ARCH=arm64` to produce the matching installer in `bin/`.

## Release builds

Publish a GitHub Release or prerelease from a tag that contains the [Release builds workflow](.github/workflows/release.yml). GitHub Actions builds the tagged commit and attaches the four assets after all builds succeed.

To prepare assets before publishing an immutable release, push the tag, create a draft release using that tag, and run **Actions → Release builds → Run workflow** with the tag. Publish the draft after the assets appear. Leaving the tag field empty runs the build for the selected ref and stores the files as workflow artifacts.
