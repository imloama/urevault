# Security Policy

## Cryptographic Design

### Encrypted Backup Vault (`vault/secrets.revault.enc`)
- **Format magic**: `REVAULT1` (8 bytes) followed by a 4-byte big-endian header length and JSON metadata header.
- **Key derivation**: `Argon2id` (`time = 3`, `memory = 64 MiB`, `threads = 4`, 16-byte CSPRNG salt) deriving 64 bytes:
  - Bytes `0..31`: `AES-256` master encryption key.
  - Bytes `32..63`: independent `HMAC-SHA256` verifier key used to authenticate `REVAULT-VAULT-VERIFY-V1` so wrong passwords are rejected immediately before decrypting payload frames.
- **Streaming authenticated encryption**:
  - Plaintext `tar.gz` stream is split into 4 MiB frames encrypted with `AES-256-GCM`.
  - Each frame `i` (`uint64`) derives a unique 12-byte nonce by XORing the random base nonce with `bigEndian64(i)` and binds `bigEndian64(i) || isFinal` (`0x00` or `0x01`) as GCM AAD.
  - Both mid-stream tampering and chunk-boundary truncation are cryptographically detected.

### Plaintext vs. Encrypted Data Boundaries
- Standard user documents and non-sensitive configs marked **Plain** are mirrored directly under `files/` so users can inspect them without tools.
- Any item marked **Encrypted** (default for `.ssh`, `.gnupg`, `.git-credentials`, `.aws`, `.azure`, `.kube`, `.docker`, `.npmrc`, `.pypirc`, `GitHub CLI`, Wi-Fi profiles, Navicat registry exports, database/terminal client configs, and browser password CSVs) is written exclusively into `vault/secrets.revault.enc`.
- Temporary clear-key Wi-Fi XMLs, temporary `.reg` exports, and user-selected browser password CSVs (when shredding is enabled) are zero-overwritten, synced, and removed via `ShredFile`.

> **Note on SSD wear-leveling**: Zero-overwrite shredding removes logical file contents and prevents casual recovery, though physical flash pages on modern SSDs are managed by the drive controller. Full-disk encryption (BitLocker) is recommended for maximum physical security.

### Local Preferences & API Key Storage
- User settings and AI chat history are stored under `%APPDATA%\ReVault\`.
- **Remember API Key** is **disabled by default**. When opted in, the API key is encrypted with Windows DPAPI (`CryptProtectData` with `CRYPTPROTECT_UI_FORBIDDEN`) bound to the current Windows user account; plaintext API keys are never written to disk. Disabling the option wipes the stored ciphertext immediately.

### AI Metadata Desensitization
- AI requests send only item ID, category, logical tokenized path (`{{USERPROFILE}}`, `{{APPDATA}}`, `{{LOCALAPPDATA}}`, `{{C_ROOT}}`), byte sizes, file counts, and up to 8 top-level child entry names (with email-like and token-like substrings redacted).
- ReVault never sends file contents, real usernames, saved passwords, Wi-Fi keys, or private keys to any AI endpoint.

## Browser & OS Compliance Boundaries
- ReVault does **not** inject into browser processes, read live credential memory, or attempt to decrypt Windows DPAPI / App-Bound Encryption blobs.
- Browser password migration relies exclusively on user-initiated official CSV export/import.

## Reporting a Vulnerability
If you discover a security vulnerability in ReVault, please report it privately via GitHub Security Advisories on the `github.com/imloama/urevault` repository rather than opening a public issue. Include reproduction steps and affected version details.
