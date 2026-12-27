# Contributing to ReVault

Thank you for your interest in contributing to **ReVault**!

## Development Setup

- **OS**: Windows 10/11 (x64) with WebView2 Runtime
- **Go**: 1.23+ (keep pure Go with `CGO_ENABLED=0`)
- **Node.js**: 20+ with `pnpm`
- **Wails**: v2 CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)

## Project Structure

```text
├── main.go                 # Wails desktop entry point
├── app.go                  # RPC bindings exposed to the frontend
├── wails.json              # Wails project & build metadata
├── internal/
│   ├── models/             # Shared JSON domain models
│   ├── crypto/             # Argon2id + framed AES-256-GCM vault & ShredFile
│   ├── scanner/            # Read-only Windows disk, browser, account & root scanners
│   ├── ai/                 # Desensitized LLM audit & multi-turn chat advisor
│   ├── engine/             # Backup, cross-user restore, env merge & conflict policies
│   └── store/              # DPAPI-backed local preferences & AI session persistence
└── frontend/
    └── src/
        ├── App.tsx         # Shell, header, theme/language toggles, mounted tabs
        ├── api.ts          # Typed Wails RPC wrapper
        ├── i18n.tsx        # Bilingual zh/en strings & metadata localizer
        ├── format.ts       # Byte formatting, category labels & password strength
        └── components/     # ScanTab, AccountsTab, AITab, BackupTab, RestoreTab
```

## Guidelines

1. **Pure Go (`CGO_ENABLED=0`)**: Avoid adding dependencies that require GCC/MSVC toolchains.
2. **Respect Security & Privacy Boundaries**:
   - Never bypass OS/DPAPI protections or inject into external processes.
   - Never log, print, or transmit credentials, private keys, API keys, or real usernames in tests or AI payloads.
   - Keep unit tests hermetic (use `t.TempDir()` and RFC 5737 test IPs; guard live host scans behind environment flags like `REVAULT_LIVE_SCAN_TEST=1`).
3. **Bilingual & Dual-Theme Parity**:
   - Add both Chinese (`zh`) and English (`en`) copy using `t(zh, en)` in `frontend/src/`.
   - Use semantic CSS variables/Tailwind tokens (`bg-app`, `bg-panel`, `bg-card`, `bg-field`, `border-line`, `text-ink`, `text-sub`, `text-muted`, `.badge-*`, `.alert-*`) so both Pure Black and Pure White themes maintain high contrast.

## Verification Checklist

Before opening a Pull Request, verify:

```powershell
go test -v ./...
cd frontend && pnpm run typecheck && pnpm run build && cd ..
wails build -clean
```

Ensure no generated artifacts (`build/bin/`, `frontend/dist/`, `frontend/wailsjs/`, `.npmrc`) or personal backup files are staged for commit.
