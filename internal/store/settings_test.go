package store

import (
	"os"
	"strings"
	"testing"

	"github.com/imloama/urevault/internal/models"
)

func TestPreferencesDPAPIRoundtripAndNoPlaintext(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	const secretKey = "sk-test-secret-revault-key-987654"

	prefs := models.UserPreferences{
		Language: "en",
		Theme:    "white",
		AIConfig: models.AIConfig{
			BaseURL:        "https://api.example.com/v1",
			Model:          "deepseek-chat",
			APIKey:         secretKey,
			RememberAPIKey: true,
			Scope:          "all",
			Mode:           "online",
		},
		ActiveSessionID: "sess-1",
	}

	if err := st.SavePreferences(prefs); err != nil {
		t.Fatalf("SavePreferences failed: %v", err)
	}

	raw, err := os.ReadFile(st.prefsPath())
	if err != nil {
		t.Fatalf("read preferences.json failed: %v", err)
	}
	if strings.Contains(string(raw), secretKey) {
		t.Fatalf("API key must NOT be stored in plaintext on disk")
	}
	if !strings.Contains(string(raw), `"encryptedApiKeyB64"`) {
		t.Fatalf("expected encryptedApiKeyB64 field in preferences.json")
	}

	loaded, err := st.LoadPreferences()
	if err != nil {
		t.Fatalf("LoadPreferences failed: %v", err)
	}
	if loaded.Language != "en" || loaded.Theme != "white" || loaded.ActiveSessionID != "sess-1" {
		t.Fatalf("unexpected prefs metadata: %+v", loaded)
	}
	if loaded.AIConfig.APIKey != secretKey {
		t.Fatalf("expected decrypted API key %q, got %q", secretKey, loaded.AIConfig.APIKey)
	}

	// Disabling RememberAPIKey must wipe stored ciphertext immediately.
	prefs.AIConfig.RememberAPIKey = false
	if err := st.SavePreferences(prefs); err != nil {
		t.Fatalf("SavePreferences (wipe) failed: %v", err)
	}
	loaded2, err := st.LoadPreferences()
	if err != nil {
		t.Fatalf("LoadPreferences after wipe failed: %v", err)
	}
	if loaded2.AIConfig.APIKey != "" {
		t.Fatalf("expected wiped API key, got %q", loaded2.AIConfig.APIKey)
	}
}

func TestSessionsPersistenceRoundtrip(t *testing.T) {
	st := &Store{Dir: t.TempDir()}
	sessions := []models.AIChatSession{
		{
			ID:        "s1",
			Title:     "目录分析会话",
			CreatedAt: "2026-12-27T14:00:00Z",
			UpdatedAt: "2026-12-27T14:05:00Z",
			Scope:     "uncertain",
			Mode:      "online",
			ItemCount: 3,
			Messages: []models.AIChatMessage{
				{ID: "m1", Role: "user", Content: "请分析待判断目录", Timestamp: "2026-12-27T14:00:00Z"},
				{
					ID:        "m2",
					Role:      "assistant",
					Content:   "已完成评估",
					Timestamp: "2026-12-27T14:01:00Z",
					Recommendations: []models.AIAnalysisItem{
						{ID: "dot-1", SoftwareName: "Codex CLI", Recommend: models.RecommendRecommended, EncryptSuggested: true, Rationale: "含登录配置"},
					},
				},
			},
			LatestRecommendations: []models.AIAnalysisItem{
				{ID: "dot-1", SoftwareName: "Codex CLI", Recommend: models.RecommendRecommended, EncryptSuggested: true, Rationale: "含登录配置"},
			},
		},
	}

	if err := st.SaveSessions(sessions); err != nil {
		t.Fatalf("SaveSessions failed: %v", err)
	}
	loaded, err := st.LoadSessions()
	if err != nil {
		t.Fatalf("LoadSessions failed: %v", err)
	}
	if len(loaded) != 1 || len(loaded[0].Messages) != 2 || len(loaded[0].LatestRecommendations) != 1 {
		t.Fatalf("unexpected loaded sessions: %+v", loaded)
	}
	if loaded[0].LatestRecommendations[0].ID != "dot-1" {
		t.Fatalf("recommendation ID mismatch: %+v", loaded[0].LatestRecommendations[0])
	}
}
