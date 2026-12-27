package crypto

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestVaultRoundtripAndVerification(t *testing.T) {
	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "secrets.revault.enc")
	password := "Str0ng!Master#Pass2026"

	payloadA := []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nTEST-KEY-DATA\n-----END OPENSSH PRIVATE KEY-----\n")
	payloadB := bytes.Repeat([]byte("browser-password-csv-row,https://example.com,user,secret\n"), 5000)

	entries := []VaultEntryMeta{
		{ID: "ssh", Name: "SSH Keys", LogicalPath: "{{USERPROFILE}}\\.ssh", Kind: "dir", TarPrefix: "items/ssh", SizeBytes: int64(len(payloadA)), FileCount: 1},
		{ID: "csv", Name: "Chrome CSV", LogicalPath: "", Kind: "csv", TarPrefix: "browser_csv/chrome.csv", SizeBytes: int64(len(payloadB)), FileCount: 1},
	}

	err := EncryptTarGzVault(vaultPath, password, entries, func(tw *tar.Writer) error {
		if err := tw.WriteHeader(&tar.Header{Name: "items/ssh/id_ed25519", Mode: 0600, Size: int64(len(payloadA))}); err != nil {
			return err
		}
		if _, err := tw.Write(payloadA); err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: "browser_csv/chrome.csv", Mode: 0600, Size: int64(len(payloadB))}); err != nil {
			return err
		}
		_, err := tw.Write(payloadB)
		return err
	})
	if err != nil {
		t.Fatalf("EncryptTarGzVault failed: %v", err)
	}

	hdr, err := VerifyVaultHeader(vaultPath, password)
	if err != nil {
		t.Fatalf("VerifyVaultHeader failed: %v", err)
	}
	if len(hdr.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(hdr.Entries))
	}

	if _, err := VerifyVaultHeader(vaultPath, "wrong-password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}

	got := map[string][]byte{}
	_, err = DecryptTarGzVault(vaultPath, password, func(th *tar.Header, r io.Reader) error {
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		got[th.Name] = data
		return nil
	})
	if err != nil {
		t.Fatalf("DecryptTarGzVault failed: %v", err)
	}
	if !bytes.Equal(got["items/ssh/id_ed25519"], payloadA) {
		t.Fatalf("payloadA mismatch")
	}
	if !bytes.Equal(got["browser_csv/chrome.csv"], payloadB) {
		t.Fatalf("payloadB mismatch")
	}
}

func TestVaultTamperAndTruncationDetection(t *testing.T) {
	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "secrets.revault.enc")
	password := "TestPass#1234"
	content := bytes.Repeat([]byte("sensitive-record-line\n"), 4000)

	err := EncryptTarGzVault(vaultPath, password, nil, func(tw *tar.Writer) error {
		if err := tw.WriteHeader(&tar.Header{Name: "a.txt", Mode: 0600, Size: int64(len(content))}); err != nil {
			return err
		}
		_, err := tw.Write(content)
		return err
	})
	if err != nil {
		t.Fatalf("EncryptTarGzVault failed: %v", err)
	}

	raw, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatal(err)
	}

	// Tamper last byte inside ciphertext/tag
	tampered := make([]byte, len(raw))
	copy(tampered, raw)
	tampered[len(tampered)-1] ^= 0xFF
	tamperedPath := filepath.Join(dir, "tampered.revault.enc")
	if err := os.WriteFile(tamperedPath, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = DecryptTarGzVault(tamperedPath, password, func(th *tar.Header, r io.Reader) error {
		_, err := io.Copy(io.Discard, r)
		return err
	})
	if err == nil {
		t.Fatalf("expected error on tampered vault")
	}

	// Truncate vault stream
	truncPath := filepath.Join(dir, "truncated.revault.enc")
	if err := os.WriteFile(truncPath, raw[:len(raw)-25], 0600); err != nil {
		t.Fatal(err)
	}
	_, err = DecryptTarGzVault(truncPath, password, func(th *tar.Header, r io.Reader) error {
		_, err := io.Copy(io.Discard, r)
		return err
	})
	if err == nil {
		t.Fatalf("expected error on truncated vault")
	}
}

func TestShredFile(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "passwords.csv")
	if err := os.WriteFile(secretPath, []byte("name,url,username,password\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ShredFile(secretPath); err != nil {
		t.Fatalf("ShredFile failed: %v", err)
	}
	if _, err := os.Stat(secretPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected file to be deleted, got %v", err)
	}
}
