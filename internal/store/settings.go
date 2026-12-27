package store

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/imloama/urevault/internal/models"
)

const (
	maxSessions             = 100
	cryptProtectUIForbidden = 0x1
)

var (
	crypt32                = syscall.NewLazyDLL("crypt32.dll")
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = kernel32.NewProc("LocalFree")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func newBlob(d []byte) *dataBlob {
	if len(d) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{
		cbData: uint32(len(d)),
		pbData: &d[0],
	}
}

func (b *dataBlob) toBytes() []byte {
	if b.cbData == 0 || b.pbData == nil {
		return nil
	}
	out := make([]byte, b.cbData)
	copy(out, unsafe.Slice(b.pbData, b.cbData))
	return out
}

func dpapiEncrypt(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, nil
	}
	in := newBlob(plain)
	var out dataBlob
	r, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(in)),
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return out.toBytes(), nil
}

func dpapiDecrypt(cipherBytes []byte) ([]byte, error) {
	if len(cipherBytes) == 0 {
		return nil, nil
	}
	in := newBlob(cipherBytes)
	var out dataBlob
	r, _, err := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(in)),
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return out.toBytes(), nil
}

type persistedPrefs struct {
	Language           string `json:"language"`
	Theme              string `json:"theme"`
	BaseURL            string `json:"baseUrl"`
	Model              string `json:"model"`
	RememberAPIKey     bool   `json:"rememberApiKey"`
	EncryptedAPIKeyB64 string `json:"encryptedApiKeyB64"`
	Scope              string `json:"scope"`
	Mode               string `json:"mode"`
	ActiveSessionID    string `json:"activeSessionId"`
}

type Store struct {
	Dir string
}

func NewDefaultStore() *Store {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return &Store{Dir: filepath.Join(base, "ReVault")}
}

func DefaultPreferences() *models.UserPreferences {
	return &models.UserPreferences{
		Language: "zh",
		Theme:    "black",
		AIConfig: models.AIConfig{
			BaseURL:        "https://api.openai.com/v1",
			Model:          "gpt-4o-mini",
			RememberAPIKey: false,
			Scope:          "uncertain",
			Mode:           "online",
		},
	}
}

func (s *Store) ensureDir() error {
	return os.MkdirAll(s.Dir, 0700)
}

func (s *Store) prefsPath() string {
	return filepath.Join(s.Dir, "preferences.json")
}

func (s *Store) sessionsPath() string {
	return filepath.Join(s.Dir, "ai_sessions.json")
}

func (s *Store) LoadPreferences() (*models.UserPreferences, error) {
	defs := DefaultPreferences()
	data, err := os.ReadFile(s.prefsPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defs, nil
		}
		return defs, err
	}
	var p persistedPrefs
	if err := json.Unmarshal(data, &p); err != nil {
		return defs, err
	}
	if p.Language == "zh" || p.Language == "en" {
		defs.Language = p.Language
	}
	if p.Theme == "black" || p.Theme == "white" {
		defs.Theme = p.Theme
	}
	if p.BaseURL != "" {
		defs.AIConfig.BaseURL = p.BaseURL
	}
	if p.Model != "" {
		defs.AIConfig.Model = p.Model
	}
	if p.Scope == "uncertain" || p.Scope == "all" {
		defs.AIConfig.Scope = p.Scope
	}
	if p.Mode == "online" || p.Mode == "offline" {
		defs.AIConfig.Mode = p.Mode
	}
	defs.AIConfig.RememberAPIKey = p.RememberAPIKey
	defs.ActiveSessionID = p.ActiveSessionID

	if p.RememberAPIKey && p.EncryptedAPIKeyB64 != "" {
		if raw, err := base64.StdEncoding.DecodeString(p.EncryptedAPIKeyB64); err == nil {
			if plain, err := dpapiDecrypt(raw); err == nil {
				defs.AIConfig.APIKey = string(plain)
			}
		}
	}
	return defs, nil
}

func (s *Store) SavePreferences(prefs models.UserPreferences) error {
	if err := s.ensureDir(); err != nil {
		return err
	}
	lang := prefs.Language
	if lang != "en" {
		lang = "zh"
	}
	theme := prefs.Theme
	if theme != "white" {
		theme = "black"
	}
	scope := prefs.AIConfig.Scope
	if scope != "all" {
		scope = "uncertain"
	}
	mode := prefs.AIConfig.Mode
	if mode != "offline" {
		mode = "online"
	}

	var encKey string
	if prefs.AIConfig.RememberAPIKey && prefs.AIConfig.APIKey != "" {
		cipherBytes, err := dpapiEncrypt([]byte(prefs.AIConfig.APIKey))
		if err != nil {
			return err
		}
		encKey = base64.StdEncoding.EncodeToString(cipherBytes)
	}

	p := persistedPrefs{
		Language:           lang,
		Theme:              theme,
		BaseURL:            prefs.AIConfig.BaseURL,
		Model:              prefs.AIConfig.Model,
		RememberAPIKey:     prefs.AIConfig.RememberAPIKey,
		EncryptedAPIKeyB64: encKey,
		Scope:              scope,
		Mode:               mode,
		ActiveSessionID:    prefs.ActiveSessionID,
	}
	return writeFileAtomicJSON(s.prefsPath(), p)
}

func (s *Store) LoadSessions() ([]models.AIChatSession, error) {
	data, err := os.ReadFile(s.sessionsPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []models.AIChatSession{}, nil
		}
		return []models.AIChatSession{}, err
	}
	var sessions []models.AIChatSession
	if err := json.Unmarshal(data, &sessions); err != nil {
		return []models.AIChatSession{}, err
	}
	if sessions == nil {
		sessions = []models.AIChatSession{}
	}
	return sessions, nil
}

func (s *Store) SaveSessions(sessions []models.AIChatSession) error {
	if err := s.ensureDir(); err != nil {
		return err
	}
	if len(sessions) > maxSessions {
		sessions = sessions[:maxSessions]
	}
	return writeFileAtomicJSON(s.sessionsPath(), sessions)
}

func writeFileAtomicJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
