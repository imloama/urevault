package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/imloama/urevault/internal/ai"
	"github.com/imloama/urevault/internal/crypto"
	"github.com/imloama/urevault/internal/engine"
	"github.com/imloama/urevault/internal/models"
	"github.com/imloama/urevault/internal/scanner"
	"github.com/imloama/urevault/internal/store"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx   context.Context
	store *store.Store
}

func NewApp() *App {
	return &App{
		store: store.NewDefaultStore(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if prefs, err := a.store.LoadPreferences(); err == nil {
		a.ApplyWindowAppearance(prefs.Theme, prefs.Language)
	}
}

func (a *App) LoadPreferences() (*models.UserPreferences, error) {
	return a.store.LoadPreferences()
}

func (a *App) SavePreferences(prefs models.UserPreferences) error {
	return a.store.SavePreferences(prefs)
}

func (a *App) LoadAISessions() ([]models.AIChatSession, error) {
	return a.store.LoadSessions()
}

func (a *App) SaveAISessions(sessions []models.AIChatSession) error {
	return a.store.SaveSessions(sessions)
}

func (a *App) ApplyWindowAppearance(theme string, lang string) {
	if a.ctx == nil {
		return
	}
	if lang == "en" {
		runtime.WindowSetTitle(a.ctx, "ReVault")
	} else {
		runtime.WindowSetTitle(a.ctx, "ReVault · 重装保险箱")
	}
	if theme == "white" {
		runtime.WindowSetLightTheme(a.ctx)
		runtime.WindowSetBackgroundColour(a.ctx, 255, 255, 255, 1)
	} else {
		runtime.WindowSetDarkTheme(a.ctx)
		runtime.WindowSetBackgroundColour(a.ctx, 0, 0, 0, 1)
	}
}

func (a *App) CheckStartupVault() string {
	return engine.DetectStartupVault()
}

func (a *App) RunFullScan() (*models.ScanReport, error) {
	return scanner.RunFullScan(), nil
}

func (a *App) SelectDirectory(title string) (string, error) {
	if a.ctx == nil {
		return "", errors.New("app context not ready")
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: title,
	})
}

func (a *App) SelectCSVFile(title string) (string, error) {
	if a.ctx == nil {
		return "", errors.New("app context not ready")
	}
	defaultDir := ""
	if profile := os.Getenv("USERPROFILE"); profile != "" {
		dl := filepath.Join(profile, "Downloads")
		if info, err := os.Stat(dl); err == nil && info.IsDir() {
			defaultDir = dl
		}
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            title,
		DefaultDirectory: defaultDir,
		Filters: []runtime.FileFilter{
			{DisplayName: "CSV (*.csv)", Pattern: "*.csv"},
			{DisplayName: "All (*.*)", Pattern: "*.*"},
		},
	})
}

func (a *App) OpenBrowserPasswordManager(browserID, exePath, profileName, managerURL string) error {
	if managerURL == "" {
		return errors.New("missing password manager URL")
	}
	if a.ctx != nil {
		_ = runtime.ClipboardSetText(a.ctx, managerURL)
	}
	id := strings.ToLower(strings.TrimSpace(browserID))
	resolvedExe := strings.TrimSpace(exePath)
	if resolvedExe == "" {
		resolvedExe = scanner.FindBrowserExeByID(id)
	}
	if resolvedExe != "" {
		var args []string
		if id == "firefox" {
			args = []string{"-new-tab", "about:blank"}
		} else {
			if p := strings.TrimSpace(profileName); p != "" {
				args = append(args, "--profile-directory="+p)
			}
			args = append(args, "about:blank")
		}
		return exec.Command(resolvedExe, args...).Start()
	}
	switch id {
	case "chrome":
		return exec.Command("cmd", "/c", "start", "", "chrome", "about:blank").Start()
	case "edge":
		return exec.Command("cmd", "/c", "start", "", "msedge", "about:blank").Start()
	case "firefox":
		return exec.Command("cmd", "/c", "start", "", "firefox", "about:blank").Start()
	default:
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", "about:blank").Start()
	}
}

func (a *App) OpenWindowsCredWiz() error {
	return exec.Command("credwiz.exe").Start()
}

func (a *App) OpenPathInExplorer(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("empty path")
	}
	return exec.Command("explorer.exe", path).Start()
}

func (a *App) AnalyzeItemsWithAI(cfg models.AIConfig, items []models.BackupItem) ([]models.AIAnalysisItem, error) {
	return ai.AnalyzeWithLLM(cfg, items, "zh")
}

func (a *App) ChatWithAI(req models.AIChatRequest) (*models.AIChatResponse, error) {
	return ai.ChatWithLLM(req)
}

func (a *App) GenerateOfflineAIPrompt(items []models.BackupItem) string {
	return ai.BuildOfflinePrompt(items, "zh")
}

func (a *App) GenerateOfflineAIPromptLang(items []models.BackupItem, lang string) string {
	return ai.BuildOfflinePrompt(items, lang)
}

func (a *App) ParseOfflineAIResponse(raw string) ([]models.AIAnalysisItem, error) {
	return ai.ParseAIResponseJSON(raw)
}

func (a *App) StartBackup(req models.BackupRequest) (*models.OperationResult, error) {
	return engine.RunBackup(req, func(evt models.ProgressEvent) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "backup:progress", evt)
		}
	})
}

func (a *App) LoadVault(vaultDir string) (*models.RestorePreview, error) {
	return engine.LoadVaultPreview(vaultDir, "")
}

func (a *App) VerifyMasterPassword(vaultDir, password string) (bool, error) {
	return engine.VerifyVaultPassword(vaultDir, password)
}

func (a *App) StartRestore(req models.RestoreRequest) (*models.OperationResult, error) {
	return engine.RunRestore(req, func(evt models.ProgressEvent) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "restore:progress", evt)
		}
	})
}

func (a *App) ShredFiles(paths []string) error {
	var errs []string
	for _, p := range paths {
		if err := crypto.ShredFile(p); err != nil && !errors.Is(err, exec.ErrNotFound) {
			errs = append(errs, fmt.Sprintf("%s: %v", p, err))
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}
