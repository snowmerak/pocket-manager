# Pocket Manager

A desktop app for discovering Tiiny devices, managing their models, and running chat and OCR inference. Built with Wails 3, Go, React (JavaScript), Vite, Tailwind CSS 4, and shadcn/ui.

## Development

Use Go 1.26 or later, the Wails 3.0.0 CLI, and Node.js 20.19+ (20.x) or 22.12+ with npm. Windows requires the Microsoft Edge WebView2 Runtime.

```sh
git clone https://github.com/snowmerak/pocket-manager.git
cd pocket-manager
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
wails3 dev
```

Run `wails3 build` to produce `bin/pocket-manager.exe` on Windows or `bin/pocket-manager` on macOS and Linux. The Wails build installs the frontend dependencies and generates the Go bindings before compiling the frontend.

## Connect to Tiiny

Install the [Tiiny CLI](https://dev.tiiny.ai/#/quickstart) to discover devices over USB-C or the local network. In **장치**, choose **장치 검색**, select a device address, and connect with the API key from TiinyOS settings. You can also enter a device IP manually and sign in with the device password. Pocket Manager keeps credentials in memory for the current connection and clears that session on disconnect.

Use **모델** to browse the store, search, download, import supported Hugging Face models, and load or unload existing models. The download queue shows device-reported progress. Tiiny documents a shared endpoint for download cancellation and model deletion. Pocket Manager checks the current device state before sending a cancel request.

Use **추론** with a loaded chat or OCR model. Chat responses stream to the window, and OCR can display recognized text or document regions over a local image.

Run `npx shadcn@latest add <component>` from `frontend/` to add more UI components.
