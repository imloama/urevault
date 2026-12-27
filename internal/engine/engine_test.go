package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/imloama/urevault/internal/crypto"
	"github.com/imloama/urevault/internal/models"
)

func TestBackupEncryptAndCrossUserRestore(t *testing.T) {
	root := t.TempDir()
	oldProfile := filepath.Join(root, "OldUser")
	newProfile := filepath.Join(root, "NewUser")
	vaultDir := filepath.Join(root, "revault-vault")
	csvPath := filepath.Join(root, "chrome_passwords.csv")

	// Prepare source plain item with cache dir
	plainSrc := filepath.Join(oldProfile, "AppData", "Roaming", "MyApp")
	if err := os.MkdirAll(filepath.Join(plainSrc, "Cache"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainSrc, "settings.json"), []byte(`{"theme":"dark"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainSrc, "Cache", "junk.bin"), []byte("cached-garbage"), 0644); err != nil {
		t.Fatal(err)
	}

	// Prepare source encrypted item (.ssh)
	sshSrc := filepath.Join(oldProfile, ".ssh")
	if err := os.MkdirAll(sshSrc, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshSrc, "id_ed25519"), []byte("PRIVATE-SSH-KEY"), 0600); err != nil {
		t.Fatal(err)
	}

	// Prepare source browser CSV to encrypt and shred
	if err := os.WriteFile(csvPath, []byte("name,url,username,password\nExample,https://example.com,u,p\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Pre-create a conflicting file in NewUser to verify .revault.bak safety
	conflictFile := filepath.Join(newProfile, "AppData", "Roaming", "MyApp", "settings.json")
	if err := os.MkdirAll(filepath.Dir(conflictFile), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conflictFile, []byte(`{"theme":"old-default"}`), 0644); err != nil {
		t.Fatal(err)
	}

	password := "MyVault!Pass2026"
	backupRes, err := RunBackup(models.BackupRequest{
		DestDir:         vaultDir,
		MasterPassword:  password,
		AllowSystemDisk: true,
		ShredSourceCSVs: true,
		SourceUsername:  "OldUser",
		SourceProfile:   oldProfile,
		Items: []models.BackupItem{
			{
				ID:          "myapp",
				Name:        "MyApp",
				Category:    models.CategoryAppData,
				SourcePath:  plainSrc,
				LogicalPath: `{{APPDATA}}\MyApp`,
				TotalBytes:  30,
				CleanBytes:  16,
				Selected:    true,
				Encrypt:     false,
				SkipCaches:  true,
				IsDir:       true,
			},
			{
				ID:          "ssh",
				Name:        "SSH",
				Category:    models.CategorySystemAccount,
				SourcePath:  sshSrc,
				LogicalPath: `{{USERPROFILE}}\.ssh`,
				TotalBytes:  15,
				CleanBytes:  15,
				Selected:    true,
				Encrypt:     true,
				SkipCaches:  true,
				IsDir:       true,
			},
		},
		BrowserCSVs: []models.BrowserCSVAttachment{
			{BrowserID: "chrome", BrowserName: "Google Chrome", ProfileName: "Default", CSVPath: csvPath},
		},
		EnvVars: []models.EnvVarEntry{
			{Scope: "User", Name: "GOROOT", Value: `D:\DevTools\go`, Kind: "REG_SZ", PointsToNonCDrive: true},
		},
	}, nil)
	if err != nil {
		t.Fatalf("RunBackup failed: %v", err)
	}
	if !backupRes.Success {
		t.Fatalf("expected backup success")
	}

	// Verify source CSV was shredded
	if _, err := os.Stat(csvPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected source CSV to be shredded after backup, got err=%v", err)
	}

	// Verify wrong password is rejected
	if _, err := RunRestore(models.RestoreRequest{
		VaultDir:            vaultDir,
		MasterPassword:      "wrong-pass",
		TargetUserProfile:   newProfile,
		SelectedItemIDs:     []string{"ssh"},
		SelectedBrowserCSVs: []string{"csv-1"},
		ConflictPolicy:      models.ConflictBackupExisting,
	}, nil); !errors.Is(err, crypto.ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword on wrong password restore, got %v", err)
	}

	// Perform valid cross-user restore
	restoreRes, err := RunRestore(models.RestoreRequest{
		VaultDir:              vaultDir,
		MasterPassword:        password,
		TargetUserProfile:     newProfile,
		SelectedItemIDs:       []string{"myapp", "ssh"},
		SelectedBrowserCSVs:   []string{"csv-1"},
		ConflictPolicy:        models.ConflictBackupExisting,
		SkipWiFiImportCommand: true,
	}, nil)
	if err != nil {
		t.Fatalf("RunRestore failed: %v", err)
	}

	// Verify conflict file was backed up as .revault.bak
	bakData, err := os.ReadFile(conflictFile + ".revault.bak")
	if err != nil || string(bakData) != `{"theme":"old-default"}` {
		t.Fatalf("expected .revault.bak preserving old content, err=%v data=%q", err, string(bakData))
	}

	// Verify new restored plain settings & cache skipped
	newData, err := os.ReadFile(conflictFile)
	if err != nil || string(newData) != `{"theme":"dark"}` {
		t.Fatalf("restored settings mismatch: %q err=%v", string(newData), err)
	}
	if _, err := os.Stat(filepath.Join(newProfile, "AppData", "Roaming", "MyApp", "Cache", "junk.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected Cache/junk.bin to be skipped")
	}

	// Verify decrypted SSH key restored under NewUser
	sshRestored, err := os.ReadFile(filepath.Join(newProfile, ".ssh", "id_ed25519"))
	if err != nil || string(sshRestored) != "PRIVATE-SSH-KEY" {
		t.Fatalf("restored SSH key mismatch: %q err=%v", string(sshRestored), err)
	}

	// Verify decrypted browser CSV extracted to Desktop\ReVault-browser-import
	if len(restoreRes.ExtractedCSVs) != 1 {
		t.Fatalf("expected 1 extracted CSV, got %v", restoreRes.ExtractedCSVs)
	}
	csvRestored, err := os.ReadFile(restoreRes.ExtractedCSVs[0])
	if err != nil || !strings.Contains(string(csvRestored), "https://example.com") {
		t.Fatalf("restored CSV mismatch: %q err=%v", string(csvRestored), err)
	}
}

func TestMergePathValuesRemapAndDedup(t *testing.T) {
	got := MergePathValues(
		`C:\Windows\System32;D:\DevTools\go\bin`,
		`C:\Users\Alice\.local\bin;D:\DevTools\go\bin;D:\Tools\bin`,
		`C:\Users\Alice`,
		`C:\Users\NewUser`,
	)
	if !strings.Contains(got, `C:\Users\NewUser\.local\bin`) {
		t.Fatalf("expected remapped profile path, got %q", got)
	}
	if strings.Count(strings.ToLower(got), `d:\devtools\go\bin`) != 1 {
		t.Fatalf("expected deduplicated go bin path, got %q", got)
	}
}
