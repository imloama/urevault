# ReVault

**Windows 系统重装前资产盘点、主密码加密备份与跨用户名迁移桌面客户端。**

[English](./README.md) | 简体中文

ReVault 基于 **Wails v2 + Go + React + TypeScript** 构建，编译产物为单个零依赖便携可执行文件 `ReVault.exe`。导出备份时会自动将 `ReVault.exe` 附带进备份仓根目录，格式化重装纯净 Windows 后可直接双击运行恢复。

---

## 核心特性

- **全盘智能盘点**
  - **浏览器多配置**（Chrome / Edge / Brave / Vivaldi / Firefox）：保留书签、历史、扩展与配置，默认自动剔除缓存。
  - **开发与云凭证**：`.ssh`、`.gitconfig`、`.git-credentials`、`.aws`、`.azure`、`.kube`、`.docker`、`.npmrc`、`.pypirc`、`.gnupg`、`GitHub CLI`。
  - **用户目录与聊天记录**：`Desktop`、`Documents`、`Downloads`、`Pictures`、`Videos`，单独识别 `WeChat Files`、`xwechat_files` 与 `Tencent Files`。
  - **AI / IDE 配置与 AppData**：`.gemini`、`.claude`、`.codex`、`.agents`、`.cursor`、`.vscode`、VS Code、Cursor、JetBrains、DBeaver、Windows Terminal、Navicat 注册表等。
  - **C 盘根目录自定义目录**：自动识别非 Windows 原生文件夹（如 `C:\Projects`、`C:\CustomApp`），防止格式化遗漏。
  - **环境与软件快照**：用户/系统环境变量（高亮非 C 盘免重装工具链）、已安装程序清单、`hosts` 以及 `winget` 导出。

- **合规的浏览器账号与系统凭据迁移**
  - Windows 上浏览器保存的密码和 Cookies 受 DPAPI / App-Bound 加密绑定，直接拷贝密文到新系统会失效。
  - ReVault 不做进程注入或绕过系统边界扒取明文。而是只读统计登录库条目数，自动复制浏览器官方密码管理地址（`chrome://password-manager/settings`、`edge://wallet/passwords`、`about:logins`）并唤起对应配置文件的新标签页，配合页面内分步导出说明引导导出 CSV，随后通过 **Argon2id + AES-256-GCM** 加密入库并零覆写粉碎明文 CSV。
  - 盘点 Windows 凭据管理器（`cmdkey`，兼容中/英文系统）、RDP 远程桌面、SMB 映射盘与 Wi-Fi 配置（支持加密打包与自动写回），支持一键调起系统原生 `credwiz.exe` 并生成 `snapshots/system_accounts_guide.md`。

- **主密码流式加密保险箱（`vault/secrets.revault.enc`）**
  - 密钥派生：`Argon2id`（`time=3`、`memory=64 MiB`、`threads=4`、16B 随机盐）同时派生 32B AES-256 加密密钥与 32B 独立 HMAC-SHA256 校验密钥（秒级验证密码正确性）。
  - 分块认证加密：4 MB 分块 `AES-256-GCM`，每块独立派生 Nonce 并将 `chunkIndex || isFinal` 绑定至 AAD，防范篡改与截断。
  - 零知识本地设计：主密码不保存于任何位置，忘记后无法恢复。

- **脱敏 AI 顾问与持久化多轮对话历史**
  - 支持 **OpenAI 兼容 API 在线分析/追问**（OpenAI、DeepSeek、Gemini 兼容端点、本地 Ollama）与 **离线提示词复制 / JSON 回填**。
  - 仅发送目录名、占位路径（不含真实用户名）、体积与前 8 个脱敏子项名，绝不读取文件内容或凭据。
  - 配置与全部历史对话自动保存至 `%APPDATA%\ReVault\`；「记住 API Key」默认关闭，开启后通过 **Windows DPAPI** 本地加密存储。

- **跨用户名恢复、双语与双主题**
  - 逻辑路径占位符（`{{USERPROFILE}}` / `{{APPDATA}}` / `{{LOCALAPPDATA}}` / `{{C_ROOT}}`）在重装更换用户名后自动映射恢复。
  - 默认冲突策略保留已有文件为 `.revault.bak`，用户 `Path` 自动去重合并并广播 `WM_SETTINGCHANGE`。
  - 支持 **中文 / English** 实时切换与 **纯黑 (`#000000`) / 纯白 (`#FFFFFF`)** 高对比度主题。

---

## 备份仓目录结构

```text
ReVault-Backup/
├── ReVault.exe                   # 自带便携恢复客户端（重装后直接双击）
├── manifest.json                 # 备份清单与逻辑路径映射
├── files/                        # 明文镜像目录（保留原始结构，便于直接查看）
├── vault/
│   └── secrets.revault.enc       # Argon2id + 分块 AES-256-GCM 加密保险箱
└── snapshots/
    ├── environment.json          # 用户与系统环境变量快照
    ├── system_accounts.json      # 系统凭据 / RDP / SMB / Wi-Fi / 开发账号清单
    ├── system_accounts_guide.md  # 可读账号迁移指南
    ├── installed_apps.json       # 已安装软件清单
    ├── hosts.bak                 # hosts 文件备份
    └── winget_packages.json      # winget 导出清单（如可用）
```

---

## 从源码构建

### 环境要求
- Windows 10/11 (x64)，已安装 WebView2 运行时
- Go 1.23+（纯 Go，`CGO_ENABLED=0`）
- Node.js 20+ 与 `pnpm`
- [Wails CLI v2](https://wails.io/)（`go install github.com/wailsapp/wails/v2/cmd/wails@latest`）

### 构建步骤

```powershell
# 运行单元测试
go test -v ./...

# 可选：在本机执行一次只读全盘扫描冒烟测试
# $env:REVAULT_LIVE_SCAN_TEST = "1"
# go test -v ./internal/scanner -run TestRunFullScanSmoke

# 前端类型检查与构建
cd frontend
pnpm install
pnpm run typecheck
pnpm run build
cd ..

# 打包便携桌面端（产物：build/bin/ReVault.exe）
wails build -clean
```

---

## 相关文档

- [安全架构说明 (SECURITY.md)](./SECURITY.md)
- [贡献指南 (CONTRIBUTING.md)](./CONTRIBUTING.md)

## 许可协议

本项目基于 [MIT License](./LICENSE) 开源。Copyright (c) 2026 imloama.
