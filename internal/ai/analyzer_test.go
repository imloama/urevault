package ai

import (
	"strings"
	"testing"

	"github.com/imloama/urevault/internal/models"
)

func TestBilingualOfflinePromptAndRedaction(t *testing.T) {
	items := []models.BackupItem{
		{
			ID:          "dot-1",
			Category:    models.CategoryDevConfig,
			Name:        "user@example.com-sk-abcdefghijklmnop",
			LogicalPath: `{{USERPROFILE}}\.demo`,
			TotalBytes:  1024 * 1024,
			CleanBytes:  1024 * 1024,
		},
	}

	zh := BuildOfflinePrompt(items, "zh")
	if !strings.Contains(zh, "Windows 重装系统备份顾问") {
		t.Fatalf("expected Chinese system prompt")
	}
	if strings.Contains(zh, "user@example.com") || strings.Contains(zh, "sk-abcdefghijklmnop") {
		t.Fatalf("expected email and token to be redacted in prompt: %s", zh)
	}

	en := BuildOfflinePrompt(items, "en")
	if !strings.Contains(en, "You are a Windows reinstall backup advisor") {
		t.Fatalf("expected English system prompt")
	}
}

func TestExtractOptionalRecommendations(t *testing.T) {
	reply := "Suggest backing up `.codex` with encryption.\n\n```json\n[{\"id\":\"dot-codex\",\"software_name\":\"Codex CLI\",\"recommend\":\"must\",\"encrypt_suggested\":true,\"rationale\":\"Contains login state.\"}]\n```"
	clean, recs := extractOptionalRecommendations(reply)
	if strings.Contains(clean, "```json") {
		t.Fatalf("expected fenced JSON to be stripped from chat reply: %q", clean)
	}
	if !strings.Contains(clean, ".codex") {
		t.Fatalf("expected explanatory text to be preserved: %q", clean)
	}
	if len(recs) != 1 || recs[0].ID != "dot-codex" || recs[0].Recommend != models.RecommendMust || !recs[0].EncryptSuggested {
		t.Fatalf("unexpected extracted recommendations: %+v", recs)
	}

	plainClean, plainRecs := extractOptionalRecommendations("Just a plain answer with no JSON.")
	if plainClean != "Just a plain answer with no JSON." || len(plainRecs) != 0 {
		t.Fatalf("unexpected plain extraction: %q %+v", plainClean, plainRecs)
	}
}
