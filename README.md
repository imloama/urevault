# ReVault

**Windows system reinstall asset audit, encrypted backup, and cross-user migration client.**

English | [简体中文](./README.zh-CN.md)

ReVault is built with **Wails v2 + Go + React + TypeScript** and compiles into a single portable executable (`ReVault.exe`). When you export a backup vault, ReVault bundles `ReVault.exe` into the vault root so you can launch it directly on a freshly formatted Windows 10/11 system without installing any runtimes.

---

## Key Features

- **Smart Full-System Scan**
  - **Browsers** (Chrome, Edge, Brave, Vivaldi, Firefox): preserves bookmarks, history, extensions, and profile settings while skipping rebuildable caches by default.
  - **Developer & Cloud Credentials**: `.ssh`, `.gitconfig`, `.git-credentials`, `.aws`, `.azure`, `.kube`, `.docker`, `.npmrc`, `.pypirc`, `.gnupg`, and `GitHub CLI`.
  - **User Folders & Chat History**: `Desktop`, `Documents`, `Downloads`, `Pictures`, `Videos`, plus dedicated detection for `WeChat Files`, `xwechat_files`, and `Tencent Files`.
  - **AI / IDE Configs & AppData**: `.gemini`, `.claude`, `.codex`, `.agents`, `.cursor`, `.vscode`, VS Code, Cursor, JetBrains, DBeaver, Windows Terminal, Navicat registry keys, and more.
  - **Custom `C:\` Root Folders**: catches non-Windows directories at the root of `C:` (such as `C:\Projects` or `C:\CustomApp`) so nothing is lost during formatting.
  - **Environment & Software Snapshots**: captures User/System environment variables (highlighting toolchains on non-`C:` drives), installed app inventory, `hosts`, and best-effort `winget export`.

- **Compliant Browser & System Account Migration**
  - Browser passwords/cookies on Windows are protected by DPAPI / App-Bound Encryption and break when copied raw across OS reinstalls.
  - ReVault never injects into browser processes or extracts raw DPAPI secrets. Instead, it estimates saved login counts read-only, copies the browser's official password manager URL (`chrome://password-manager/settings`, `edge://wallet/passwords`, `about:logins`) and focuses that profile with step-by-step export instructions, then encrypts your exported CSV with **Argon2id + AES-256-GCM** and securely shreds the plaintext CSV.
  - Inventories Windows Credential Manager entries (`cmdkey`, English & Chinese locales), saved RDP hosts, mapped SMB drives, and Wi-Fi profiles (optionally encrypted and auto-restored). Provides a 1-click button to launch native `credwiz.exe` and writes `snapshots/system_accounts_guide.md`.

- **Master-Password Encrypted Vault (`vault/secrets.revault.enc`)**
  - Key derivation: `Argon2id` (`time=3`, `memory=64 MiB`, `threads=4`, 16-byte random salt) producing a 32-byte AES-256 key and a separate 32-byte HMAC-SHA256 verifier key for instant password checking.
  - Authenticated streaming encryption: 4 MB framed `AES-256-GCM` chunks with per-chunk nonce derivation and `chunkIndex || isFinal` AAD to detect tampering and truncation.
  - Zero-knowledge local design: your master password is never saved anywhere and cannot be recovered if forgotten.

- **Desensitized AI Advisor with Persistent Multi-Turn History**
  - Supports **OpenAI-compatible APIs** (OpenAI, DeepSeek, Gemini OpenAI-compatible endpoints, local Ollama) and **offline prompt/JSON copy-paste**.
  - Sends only directory names, tokenized paths (no real username), sizes, and up to 8 redacted child entry names—never file contents or credentials.
  - Persists configuration and full conversation history locally under `%APPDATA%\ReVault\`. API key persistence is **opt-in** and encrypted with **Windows DPAPI** when enabled.

- **Cross-User Restore & Bilingual UI**
  - Logical path tokens (`{{USERPROFILE}}`, `{{APPDATA}}`, `{{LOCALAPPDATA}}`, `{{C_ROOT}}`) automatically remap to the new Windows username after reinstalling.
  - Default conflict policy backs up existing files as `.revault.bak`. Restoring User `Path` merges and deduplicates entries before broadcasting `WM_SETTINGCHANGE`.
  - Built-in **English / 简体中文** switcher and **Pure Black (`#000000`) / Pure White (`#FFFFFF`)** themes.

---

## Vault Directory Structure

```text
ReVault-Backup/
├── ReVault.exe                   # Portable restore client bundled automatically
├── manifest.json                 # Asset metadata and logical path mappings
├── files/                        # Plain mirror preserving original directory layout
├── vault/
│   └── secrets.revault.enc       # Argon2id + chunked AES-256-GCM encrypted vault
└── snapshots/
    ├── environment.json          # User & System environment variables
    ├── system_accounts.json      # Credential / RDP / SMB / Wi-Fi / dev account inventory
    ├── system_accounts_guide.md  # Human-readable migration checklist
    ├── installed_apps.json       # Installed applications list
    ├── hosts.bak                 # Backup of system hosts file
    └── winget_packages.json      # winget export (when available)
```

---

## Build from Source

### Prerequisites
- Windows 10/11 (x64) with WebView2 Runtime
- Go 1.23+ (`CGO_ENABLED=0`)
- Node.js 20+ and `pnpm`
- [Wails CLI v2](https://wails.io/) (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)

### Commands

```powershell
# Run unit tests
go test -v ./...

# Optional: run live read-only scan smoke test against the current host
# $env:REVAULT_LIVE_SCAN_TEST = "1"
# go test -v ./internal/scanner -run TestRunFullScanSmoke

# Typecheck and build frontend
cd frontend
pnpm install
pnpm run typecheck
pnpm run build
cd ..

# Build portable desktop executable (output: build/bin/ReVault.exe)
wails build -clean
```

---

## Documentation

- [Security Architecture & Threat Model](./SECURITY.md)
- [Contributing Guide](./CONTRIBUTING.md)

## Third-Party Acknowledgments

Built with [Wails](https://wails.io/), [Go](https://go.dev/), [React](https://react.dev/), [Vite](https://vitejs.dev/), [Tailwind CSS](https://tailwindcss.com/), and [Lucide Icons](https://lucide.dev/).

## License

Released under the [MIT License](./LICENSE). Copyright (c) 2026 imloama.
