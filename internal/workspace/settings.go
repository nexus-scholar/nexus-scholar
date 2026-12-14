package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Installation settings live in the catalog DB (installation_settings, schema
// v5), never in a workspace DB, so workspace backups cannot contain them.
// Values at rest are plaintext under the 0700 data root. HTTP responses never
// contain API key values: only a configured flag and its source. Keys are
// never resolved to callers over HTTP; ResolveAPIKey is for future server-side
// adapters only and is not exposed over the wire.

const (
	settingContactEmail       = "contact_email"
	settingOpenAlexKey        = "discovery.openalex_api_key"
	settingSemanticScholarKey = "discovery.semantic_scholar_api_key"
	settingDefaultSeat        = "general.default_seat"
)

func llmBaseURLKey(provider string) string { return "llm." + provider + ".base_url" }
func llmModelKey(provider string) string   { return "llm." + provider + ".model" }
func llmAPIKeyKey(provider string) string  { return "llm." + provider + ".api_key" }

var llmProviders = []string{"openai_compatible", "anthropic", "gemini"}

// KeyStatus reports whether a secret is configured and where it comes from,
// without ever exposing the value. Source is "stored", "environment" or "none".
type KeyStatus struct {
	Configured bool   `json:"configured"`
	Source     string `json:"source"`
}

type LLMProviderSettings struct {
	BaseURL string    `json:"base_url"`
	Model   string    `json:"model"`
	APIKey  KeyStatus `json:"api_key"`
}

type DiscoverySettings struct {
	OpenAlexAPIKey        KeyStatus `json:"openalex_api_key"`
	SemanticScholarAPIKey KeyStatus `json:"semantic_scholar_api_key"`
}

type GeneralSettings struct {
	DefaultSeat string `json:"default_seat"`
}

// SettingsView is the masked installation-settings view returned over HTTP.
// It contains no secret values.
type SettingsView struct {
	ContactEmail string                         `json:"contact_email"`
	Discovery    DiscoverySettings              `json:"discovery"`
	LLM          map[string]LLMProviderSettings `json:"llm"`
	General      GeneralSettings                `json:"general"`
}

// SettingsPatch is a typed partial update. A nil pointer leaves the field
// unchanged. For non-secret fields a present empty string clears the stored
// value. For API key fields a present empty string (after trimming) also
// leaves the key unchanged; pass the storage key name in ClearKeys to remove
// a saved key explicitly. ClearKeys entries are applied after sets, so a key
// named in both lists in one patch ends cleared.
type SettingsPatch struct {
	ContactEmail *string         `json:"contact_email"`
	Discovery    *DiscoveryPatch `json:"discovery"`
	LLM          *LLMPatch       `json:"llm"`
	General      *GeneralPatch   `json:"general"`
	ClearKeys    []string        `json:"clear_keys"`
}

type DiscoveryPatch struct {
	OpenAlexAPIKey        *string `json:"openalex_api_key"`
	SemanticScholarAPIKey *string `json:"semantic_scholar_api_key"`
}

type LLMPatch struct {
	OpenAICompatible *LLMProviderPatch `json:"openai_compatible"`
	Anthropic        *LLMProviderPatch `json:"anthropic"`
	Gemini           *LLMProviderPatch `json:"gemini"`
}

type LLMProviderPatch struct {
	BaseURL *string `json:"base_url"`
	Model   *string `json:"model"`
	APIKey  *string `json:"api_key"`
}

type GeneralPatch struct {
	DefaultSeat *string `json:"default_seat"`
}

// SettingsValidationError maps to a 422 with the offending JSON field path.
type SettingsValidationError struct {
	Field   string
	Message string
}

func (e *SettingsValidationError) Error() string { return e.Message }

var knownClearKeys = map[string]bool{
	settingOpenAlexKey:                true,
	settingSemanticScholarKey:         true,
	llmAPIKeyKey("openai_compatible"): true,
	llmAPIKeyKey("anthropic"):         true,
	llmAPIKeyKey("gemini"):            true,
}

func settingsEnvKey(storageKey string) string {
	switch storageKey {
	case settingOpenAlexKey:
		return "SCHOLAR_OPENALEX_KEY"
	case settingSemanticScholarKey:
		return "SCHOLAR_S2_KEY"
	case llmAPIKeyKey("openai_compatible"):
		return "OPENAI_API_KEY"
	case llmAPIKeyKey("anthropic"):
		return "ANTHROPIC_API_KEY"
	case llmAPIKeyKey("gemini"):
		return "GEMINI_API_KEY"
	}
	return ""
}

// resolveSettingsKey maps a caller-facing provider name (or a full storage
// key) to its storage key, if any.
func resolveSettingsKey(provider string) string {
	switch provider {
	case "openalex", settingOpenAlexKey:
		return settingOpenAlexKey
	case "semantic_scholar", "s2", settingSemanticScholarKey:
		return settingSemanticScholarKey
	case "openai_compatible", llmAPIKeyKey("openai_compatible"):
		return llmAPIKeyKey("openai_compatible")
	case "anthropic", llmAPIKeyKey("anthropic"):
		return llmAPIKeyKey("anthropic")
	case "gemini", llmAPIKeyKey("gemini"):
		return llmAPIKeyKey("gemini")
	}
	return ""
}

// ResolveAPIKey returns the effective secret for a provider: the stored value
// first, then the environment. The returned source is "stored",
// "environment" or "none". This is server-internal only and must never be
// exposed over HTTP.
func (s *Store) ResolveAPIKey(ctx context.Context, provider string) (string, string) {
	key := resolveSettingsKey(provider)
	if key == "" {
		return "", "none"
	}
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM installation_settings WHERE key=?`, key).Scan(&stored)
	if err == nil && strings.TrimSpace(stored) != "" {
		return stored, "stored"
	}
	if env := settingsEnvKey(key); env != "" {
		if value := strings.TrimSpace(os.Getenv(env)); value != "" {
			return value, "environment"
		}
	}
	return "", "none"
}

// LLMBaseURL returns the stored base URL for one model provider, or "" when
// unset or unknown. It is server-internal: HTTP exposes only the masked view.
func (s *Store) LLMBaseURL(ctx context.Context, provider string) (string, error) {
	return s.llmSetting(ctx, provider, llmBaseURLKey)
}

// LLMModel returns the stored model for one model provider, or "" when unset
// or unknown. It is server-internal: HTTP exposes only the masked view.
func (s *Store) LLMModel(ctx context.Context, provider string) (string, error) {
	return s.llmSetting(ctx, provider, llmModelKey)
}

func (s *Store) llmSetting(ctx context.Context, provider string, key func(string) string) (string, error) {
	known := false
	for _, candidate := range llmProviders {
		if provider == candidate {
			known = true
			break
		}
	}
	if !known {
		return "", nil
	}
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM installation_settings WHERE key=?`, key(provider)).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(value), nil
}

// ContactEmail returns the effective polite-pool contact: the stored value
// first, then the environment. Installation-local; never scoped to a caller.
func (s *Store) ContactEmail(ctx context.Context) string {
	var stored string
	if err := s.db.QueryRowContext(ctx, `SELECT value FROM installation_settings WHERE key=?`, settingContactEmail).Scan(&stored); err == nil {
		if email := strings.TrimSpace(stored); email != "" {
			return email
		}
	}
	return strings.TrimSpace(os.Getenv("SCHOLAR_MAILTO"))
}

func (s *Store) keyStatus(ctx context.Context, stored map[string]string, storageKey string) KeyStatus {
	if strings.TrimSpace(stored[storageKey]) != "" {
		return KeyStatus{Configured: true, Source: "stored"}
	}
	if env := settingsEnvKey(storageKey); env != "" && strings.TrimSpace(os.Getenv(env)) != "" {
		return KeyStatus{Configured: true, Source: "environment"}
	}
	return KeyStatus{Configured: false, Source: "none"}
}

func (s *Store) loadSettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key,value FROM installation_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		values[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

// GetSettings returns the masked installation settings for a session actor.
// The actor is required so the handler can scope access to an authenticated
// local session; settings themselves are installation-local, not per-actor.
func (s *Store) GetSettings(ctx context.Context, actor string) (SettingsView, error) {
	if strings.TrimSpace(actor) == "" {
		return SettingsView{}, errors.New("actor required")
	}
	stored, err := s.loadSettings(ctx)
	if err != nil {
		return SettingsView{}, err
	}
	email := stored[settingContactEmail]
	if strings.TrimSpace(email) == "" {
		email = strings.TrimSpace(os.Getenv("SCHOLAR_MAILTO"))
	}
	view := SettingsView{
		ContactEmail: email,
		Discovery: DiscoverySettings{
			OpenAlexAPIKey:        s.keyStatus(ctx, stored, settingOpenAlexKey),
			SemanticScholarAPIKey: s.keyStatus(ctx, stored, settingSemanticScholarKey),
		},
		LLM: map[string]LLMProviderSettings{},
		General: GeneralSettings{
			DefaultSeat: stored[settingDefaultSeat],
		},
	}
	for _, provider := range llmProviders {
		view.LLM[provider] = LLMProviderSettings{
			BaseURL: stored[llmBaseURLKey(provider)],
			Model:   stored[llmModelKey(provider)],
			APIKey:  s.keyStatus(ctx, stored, llmAPIKeyKey(provider)),
		}
	}
	return view, nil
}

func validateBounded(value, field string, maxRunes int) error {
	if utf8.RuneCountInString(value) > maxRunes {
		return &SettingsValidationError{Field: field, Message: fmt.Sprintf("Provide at most %d characters.", maxRunes)}
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return &SettingsValidationError{Field: field, Message: "Value contains control characters."}
		}
	}
	return nil
}

func validateSettingsPatch(patch SettingsPatch) error {
	if patch.ContactEmail != nil {
		email := strings.TrimSpace(*patch.ContactEmail)
		if err := validateBounded(email, "contact_email", 254); err != nil {
			return err
		}
		if email != "" {
			addr, err := mail.ParseAddress(email)
			if err != nil || addr.Address != email || !strings.Contains(email, "@") {
				return &SettingsValidationError{Field: "contact_email", Message: "Provide a valid email address."}
			}
		}
	}
	if patch.Discovery != nil {
		for _, kv := range []struct {
			value *string
			field string
		}{{patch.Discovery.OpenAlexAPIKey, "discovery.openalex_api_key"}, {patch.Discovery.SemanticScholarAPIKey, "discovery.semantic_scholar_api_key"}} {
			if kv.value != nil {
				if err := validateBounded(strings.TrimSpace(*kv.value), kv.field, 512); err != nil {
					return err
				}
			}
		}
	}
	if patch.LLM != nil {
		providers := []struct {
			name  string
			patch *LLMProviderPatch
		}{{"openai_compatible", patch.LLM.OpenAICompatible}, {"anthropic", patch.LLM.Anthropic}, {"gemini", patch.LLM.Gemini}}
		for _, p := range providers {
			if p.patch == nil {
				continue
			}
			prefix := "llm." + p.name
			if p.patch.BaseURL != nil {
				if err := validateBaseURL(strings.TrimSpace(*p.patch.BaseURL), prefix+".base_url"); err != nil {
					return err
				}
			}
			if p.patch.Model != nil {
				if err := validateBounded(strings.TrimSpace(*p.patch.Model), prefix+".model", 120); err != nil {
					return err
				}
			}
			if p.patch.APIKey != nil {
				if err := validateBounded(strings.TrimSpace(*p.patch.APIKey), prefix+".api_key", 512); err != nil {
					return err
				}
			}
		}
	}
	if patch.General != nil && patch.General.DefaultSeat != nil {
		if err := validateBounded(strings.TrimSpace(*patch.General.DefaultSeat), "general.default_seat", 120); err != nil {
			return err
		}
	}
	if len(patch.ClearKeys) > len(knownClearKeys) {
		return &SettingsValidationError{Field: "clear_keys", Message: "Too many clear_keys entries."}
	}
	for _, raw := range patch.ClearKeys {
		key := strings.TrimSpace(raw)
		if key == "" || !knownClearKeys[key] {
			return &SettingsValidationError{Field: "clear_keys", Message: "clear_keys entries must name a known API key setting."}
		}
	}
	return nil
}

func validateBaseURL(value, field string) error {
	if value == "" {
		return nil
	}
	if err := validateBounded(value, field, 512); err != nil {
		return err
	}
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || u.User != nil {
		return &SettingsValidationError{Field: field, Message: "Provide a valid URL with a host."}
	}
	host := u.Hostname()
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if strings.EqualFold(host, "localhost") {
			return nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
		return &SettingsValidationError{Field: field, Message: "Plain http base URLs are allowed only for loopback hosts."}
	default:
		return &SettingsValidationError{Field: field, Message: "Base URL must use https (or http for loopback hosts)."}
	}
}

// UpdateSettings applies a validated patch and returns the refreshed masked
// view. Semantics: present empty non-secret values clear the stored value;
// present empty API key values leave the key unchanged; ClearKeys removes
// saved keys explicitly and wins over a set in the same patch.
func (s *Store) UpdateSettings(ctx context.Context, actor string, patch SettingsPatch) (SettingsView, error) {
	if strings.TrimSpace(actor) == "" {
		return SettingsView{}, errors.New("actor required")
	}
	if err := validateSettingsPatch(patch); err != nil {
		return SettingsView{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SettingsView{}, err
	}
	defer tx.Rollback()

	set := func(key, value string) error {
		if value == "" {
			_, err := tx.ExecContext(ctx, `DELETE FROM installation_settings WHERE key=?`, key)
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO installation_settings(key,value,updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`, key, value, now)
		return err
	}
	setKey := func(key string, value *string) error {
		if value == nil {
			return nil
		}
		trimmed := strings.TrimSpace(*value)
		if trimmed == "" {
			return nil // blank key field: leave unchanged (use clear_keys to remove)
		}
		return set(key, trimmed)
	}

	if patch.ContactEmail != nil {
		if err := set(settingContactEmail, strings.TrimSpace(*patch.ContactEmail)); err != nil {
			return SettingsView{}, err
		}
	}
	if patch.Discovery != nil {
		if err := setKey(settingOpenAlexKey, patch.Discovery.OpenAlexAPIKey); err != nil {
			return SettingsView{}, err
		}
		if err := setKey(settingSemanticScholarKey, patch.Discovery.SemanticScholarAPIKey); err != nil {
			return SettingsView{}, err
		}
	}
	if patch.LLM != nil {
		providers := []struct {
			name  string
			patch *LLMProviderPatch
		}{{"openai_compatible", patch.LLM.OpenAICompatible}, {"anthropic", patch.LLM.Anthropic}, {"gemini", patch.LLM.Gemini}}
		for _, p := range providers {
			if p.patch == nil {
				continue
			}
			if p.patch.BaseURL != nil {
				if err := set(llmBaseURLKey(p.name), strings.TrimSpace(*p.patch.BaseURL)); err != nil {
					return SettingsView{}, err
				}
			}
			if p.patch.Model != nil {
				if err := set(llmModelKey(p.name), strings.TrimSpace(*p.patch.Model)); err != nil {
					return SettingsView{}, err
				}
			}
			if err := setKey(llmAPIKeyKey(p.name), p.patch.APIKey); err != nil {
				return SettingsView{}, err
			}
		}
	}
	if patch.General != nil && patch.General.DefaultSeat != nil {
		if err := set(settingDefaultSeat, strings.TrimSpace(*patch.General.DefaultSeat)); err != nil {
			return SettingsView{}, err
		}
	}
	seenClear := map[string]bool{}
	for _, raw := range patch.ClearKeys {
		key := strings.TrimSpace(raw)
		if seenClear[key] {
			continue
		}
		seenClear[key] = true
		if _, err := tx.ExecContext(ctx, `DELETE FROM installation_settings WHERE key=?`, key); err != nil {
			return SettingsView{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return SettingsView{}, err
	}
	return s.GetSettings(ctx, actor)
}
