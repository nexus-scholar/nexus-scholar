package workspace

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"app/internal/ai"
)

// AI connections are stored as one JSON value plus the active id, in the same
// installation_settings table as the legacy per-provider profile keys. Values
// at rest are plaintext (DPAPI is deferred); HTTP responses carry only masked
// key status. Legacy keys are migrated once and left in place.

const (
	settingAIConnections      = "llm.connections"
	settingAIActiveConnection = "llm.active_connection"

	// MaxAIConnections bounds one installation's connection list.
	MaxAIConnections = 10
)

// ErrAIConnectionNotFound reports an unknown connection id.
var ErrAIConnectionNotFound = errors.New("ai connection not found")

// AIConnection is the stored form, including the secret. It never leaves the
// server: AIConnectionView is the HTTP shape.
type AIConnection struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	APIKey  string `json:"api_key,omitempty"`
}

// AIConnectionView masks one connection: the key becomes a status only.
type AIConnectionView struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Kind    string    `json:"kind"`
	BaseURL string    `json:"base_url"`
	Model   string    `json:"model"`
	APIKey  KeyStatus `json:"api_key"`
}

// AISettingsView is the AI part of the installation settings view.
type AISettingsView struct {
	Connections []AIConnectionView `json:"connections"`
	ActiveID    string             `json:"active_id"`
}

// AIConnectionInput is a create (empty ID) or update (existing ID) request.
// APIKey nil or blank keeps the saved key; ClearAPIKey removes it.
type AIConnectionInput struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	BaseURL     string  `json:"base_url"`
	Model       string  `json:"model"`
	APIKey      *string `json:"api_key"`
	ClearAPIKey bool    `json:"clear_api_key"`
}

type aiConnectionState struct {
	connections []AIConnection
	activeID    string
}

func settingValue(ctx context.Context, query interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, key string) (string, error) {
	var value string
	err := query.QueryRowContext(ctx, `SELECT value FROM installation_settings WHERE key=?`, key).Scan(&value)
	return value, err
}

func parseAIConnections(raw string) ([]AIConnection, error) {
	if strings.TrimSpace(raw) == "" {
		return []AIConnection{}, nil
	}
	var connections []AIConnection
	if err := json.Unmarshal([]byte(raw), &connections); err != nil {
		return nil, fmt.Errorf("decode ai connections: %w", err)
	}
	if connections == nil {
		connections = []AIConnection{}
	}
	return connections, nil
}

// aiConnectionState reads the stored list, migrating legacy profiles the first
// time the connections key is absent.
func (s *Store) aiConnectionState(ctx context.Context) (aiConnectionState, error) {
	raw, err := settingValue(ctx, s.db, settingAIConnections)
	if err == nil {
		connections, parseErr := parseAIConnections(raw)
		if parseErr != nil {
			return aiConnectionState{}, parseErr
		}
		active, activeErr := settingValue(ctx, s.db, settingAIActiveConnection)
		if errors.Is(activeErr, sql.ErrNoRows) {
			active = ""
		} else if activeErr != nil {
			return aiConnectionState{}, activeErr
		}
		return aiConnectionState{connections: connections, activeID: strings.TrimSpace(active)}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return aiConnectionState{}, err
	}
	return s.migrateAIConnections(ctx)
}

func (s *Store) migrateAIConnections(ctx context.Context) (aiConnectionState, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return aiConnectionState{}, err
	}
	defer tx.Rollback()
	state, err := loadAIConnectionStateTx(ctx, tx)
	if err != nil {
		return aiConnectionState{}, err
	}
	if err := tx.Commit(); err != nil {
		return aiConnectionState{}, err
	}
	return state, nil
}

// loadAIConnectionStateTx reads or migrates the list inside an existing
// transaction. Migration is idempotent: once the connections key exists (even
// as an empty list) legacy keys are never converted again.
func loadAIConnectionStateTx(ctx context.Context, tx *sql.Tx) (aiConnectionState, error) {
	raw, err := settingValue(ctx, tx, settingAIConnections)
	if err == nil {
		connections, parseErr := parseAIConnections(raw)
		if parseErr != nil {
			return aiConnectionState{}, parseErr
		}
		active, activeErr := settingValue(ctx, tx, settingAIActiveConnection)
		if errors.Is(activeErr, sql.ErrNoRows) {
			active = ""
		} else if activeErr != nil {
			return aiConnectionState{}, activeErr
		}
		return aiConnectionState{connections: connections, activeID: strings.TrimSpace(active)}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return aiConnectionState{}, err
	}
	legacy, err := legacyAIConnectionState(ctx, tx)
	if err != nil {
		return aiConnectionState{}, err
	}
	if err := persistAIConnectionState(ctx, tx, legacy); err != nil {
		return aiConnectionState{}, err
	}
	return legacy, nil
}

func legacyAIConnectionState(ctx context.Context, tx *sql.Tx) (aiConnectionState, error) {
	state := aiConnectionState{connections: []AIConnection{}}
	for _, provider := range llmProviders {
		model, err := settingValueOrEmpty(ctx, tx, llmModelKey(provider))
		if err != nil {
			return aiConnectionState{}, err
		}
		if strings.TrimSpace(model) == "" {
			continue
		}
		baseURL, err := settingValueOrEmpty(ctx, tx, llmBaseURLKey(provider))
		if err != nil {
			return aiConnectionState{}, err
		}
		key, err := settingValueOrEmpty(ctx, tx, llmAPIKeyKey(provider))
		if err != nil {
			return aiConnectionState{}, err
		}
		effective := strings.TrimSpace(key)
		if effective == "" {
			effective = strings.TrimSpace(os.Getenv(settingsEnvKey(llmAPIKeyKey(provider))))
		}
		if effective == "" {
			continue
		}
		state.connections = append(state.connections, AIConnection{
			ID:      "legacy-" + strings.ReplaceAll(provider, "_", "-"),
			Name:    legacyProviderLabel(provider),
			Kind:    provider,
			BaseURL: strings.TrimSpace(baseURL),
			Model:   strings.TrimSpace(model),
			APIKey:  strings.TrimSpace(key),
		})
	}
	if len(state.connections) > 0 {
		state.activeID = state.connections[0].ID
	}
	return state, nil
}

func legacyProviderLabel(provider string) string {
	switch provider {
	case "openai_compatible":
		return "OpenAI-compatible"
	case "anthropic":
		return "Anthropic"
	case "gemini":
		return "Gemini"
	}
	return provider
}

func settingValueOrEmpty(ctx context.Context, tx *sql.Tx, key string) (string, error) {
	value, err := settingValue(ctx, tx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

func persistAIConnectionState(ctx context.Context, tx *sql.Tx, state aiConnectionState) error {
	connections := state.connections
	if connections == nil {
		connections = []AIConnection{}
	}
	encoded, err := json.Marshal(connections)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `INSERT INTO installation_settings(key,value,updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`, settingAIConnections, string(encoded), now); err != nil {
		return err
	}
	if state.activeID == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM installation_settings WHERE key=?`, settingAIActiveConnection)
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO installation_settings(key,value,updated_at) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`, settingAIActiveConnection, state.activeID, now)
	return err
}

// AIConnections implements ai.ConnectionSource: the saved connections without
// secrets, in display order, plus the active id.
func (s *Store) AIConnections(ctx context.Context) ([]ai.Connection, string, error) {
	state, err := s.aiConnectionState(ctx)
	if err != nil {
		return nil, "", err
	}
	connections := make([]ai.Connection, 0, len(state.connections))
	for _, item := range state.connections {
		connections = append(connections, ai.Connection{
			ID:      item.ID,
			Name:    item.Name,
			Kind:    ai.Kind(item.Kind),
			BaseURL: item.BaseURL,
			Model:   item.Model,
		})
	}
	return connections, state.activeID, nil
}

func connectionKey(item AIConnection) (string, string) {
	if key := strings.TrimSpace(item.APIKey); key != "" {
		return key, "stored"
	}
	if env := ai.EnvironmentKey(ai.Kind(item.Kind)); env != "" {
		if value := strings.TrimSpace(os.Getenv(env)); value != "" {
			return value, "environment"
		}
	}
	return "", "none"
}

// ResolveConnectionAPIKey implements ai.ConnectionSource. It is
// server-internal and never exposed over HTTP.
func (s *Store) ResolveConnectionAPIKey(ctx context.Context, connectionID string) (string, string) {
	state, err := s.aiConnectionState(ctx)
	if err != nil {
		return "", "none"
	}
	for _, item := range state.connections {
		if item.ID == connectionID {
			return connectionKey(item)
		}
	}
	return "", "none"
}

// ResolveAIConnection returns one saved connection and its effective key for
// server-side discovery. The key is never serialized into a response.
func (s *Store) ResolveAIConnection(ctx context.Context, connectionID string) (ai.Connection, string, error) {
	state, err := s.aiConnectionState(ctx)
	if err != nil {
		return ai.Connection{}, "", err
	}
	for _, item := range state.connections {
		if item.ID != connectionID {
			continue
		}
		key, _ := connectionKey(item)
		return ai.Connection{
			ID:      item.ID,
			Name:    item.Name,
			Kind:    ai.Kind(item.Kind),
			BaseURL: item.BaseURL,
			Model:   item.Model,
		}, key, nil
	}
	return ai.Connection{}, "", ErrAIConnectionNotFound
}

func (s *Store) aiSettingsView(ctx context.Context) (AISettingsView, error) {
	state, err := s.aiConnectionState(ctx)
	if err != nil {
		return AISettingsView{}, err
	}
	views := make([]AIConnectionView, 0, len(state.connections))
	for _, item := range state.connections {
		_, source := connectionKey(item)
		views = append(views, AIConnectionView{
			ID:      item.ID,
			Name:    item.Name,
			Kind:    item.Kind,
			BaseURL: item.BaseURL,
			Model:   item.Model,
			APIKey:  KeyStatus{Configured: source != "none", Source: source},
		})
	}
	return AISettingsView{Connections: views, ActiveID: state.activeID}, nil
}

func validateConnectionBaseURL(value, field string) error {
	if value == "" {
		return nil
	}
	if err := validateBounded(value, field, 512); err != nil {
		return err
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return &SettingsValidationError{Field: field, Message: "Provide a valid URL with a host."}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return &SettingsValidationError{Field: field, Message: "Base URL must use http or https."}
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return &SettingsValidationError{Field: field, Message: "Base URL must not include a query or fragment."}
	}
	return nil
}

func validConnectionID(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func normalizeAIConnectionInput(input AIConnectionInput) (AIConnectionInput, error) {
	input.ID = strings.TrimSpace(input.ID)
	input.Name = strings.TrimSpace(input.Name)
	input.Kind = strings.TrimSpace(input.Kind)
	input.BaseURL = strings.TrimSpace(input.BaseURL)
	input.Model = strings.TrimSpace(input.Model)
	if input.ID != "" && !validConnectionID(input.ID) {
		return input, &SettingsValidationError{Field: "ai.connections.id", Message: "Provide a connection id of at most 64 letters, digits, dashes or underscores."}
	}
	if input.Name == "" {
		return input, &SettingsValidationError{Field: "ai.connections.name", Message: "Provide a connection name."}
	}
	if err := validateBounded(input.Name, "ai.connections.name", 80); err != nil {
		return input, err
	}
	if !ai.KnownKind(ai.Kind(input.Kind)) {
		return input, &SettingsValidationError{Field: "ai.connections.kind", Message: "Use a known provider kind."}
	}
	if err := validateConnectionBaseURL(input.BaseURL, "ai.connections.base_url"); err != nil {
		return input, err
	}
	if err := validateBounded(input.Model, "ai.connections.model", 120); err != nil {
		return input, err
	}
	if input.APIKey != nil {
		if err := validateBounded(strings.TrimSpace(*input.APIKey), "ai.connections.api_key", 512); err != nil {
			return input, err
		}
	}
	return input, nil
}

func connectionNameTaken(connections []AIConnection, name, exceptID string) bool {
	for _, item := range connections {
		if item.ID == exceptID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(item.Name), name) {
			return true
		}
	}
	return false
}

func newAIConnectionID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// UpsertAIConnection creates a connection when the id is empty and updates an
// existing one otherwise, then returns the refreshed masked view.
func (s *Store) UpsertAIConnection(ctx context.Context, actor string, input AIConnectionInput) (SettingsView, error) {
	if strings.TrimSpace(actor) == "" {
		return SettingsView{}, errors.New("actor required")
	}
	normalized, err := normalizeAIConnectionInput(input)
	if err != nil {
		return SettingsView{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SettingsView{}, err
	}
	defer tx.Rollback()
	state, err := loadAIConnectionStateTx(ctx, tx)
	if err != nil {
		return SettingsView{}, err
	}
	if normalized.ID == "" {
		if len(state.connections) >= MaxAIConnections {
			return SettingsView{}, &SettingsValidationError{Field: "ai.connections", Message: fmt.Sprintf("Use at most %d connections.", MaxAIConnections)}
		}
		if connectionNameTaken(state.connections, normalized.Name, "") {
			return SettingsView{}, &SettingsValidationError{Field: "ai.connections.name", Message: "Connection names must be unique."}
		}
		id, err := newAIConnectionID()
		if err != nil {
			return SettingsView{}, err
		}
		item := AIConnection{ID: id, Name: normalized.Name, Kind: normalized.Kind, BaseURL: normalized.BaseURL, Model: normalized.Model}
		if normalized.APIKey != nil {
			item.APIKey = strings.TrimSpace(*normalized.APIKey)
		}
		state.connections = append(state.connections, item)
		if state.activeID == "" {
			state.activeID = item.ID
		}
	} else {
		index := -1
		for i, item := range state.connections {
			if item.ID == normalized.ID {
				index = i
				break
			}
		}
		if index < 0 {
			return SettingsView{}, ErrAIConnectionNotFound
		}
		if connectionNameTaken(state.connections, normalized.Name, normalized.ID) {
			return SettingsView{}, &SettingsValidationError{Field: "ai.connections.name", Message: "Connection names must be unique."}
		}
		item := state.connections[index]
		kindChanged := item.Kind != normalized.Kind
		item.Name = normalized.Name
		item.Kind = normalized.Kind
		item.BaseURL = normalized.BaseURL
		item.Model = normalized.Model
		switch {
		case normalized.ClearAPIKey:
			item.APIKey = ""
		case normalized.APIKey != nil && strings.TrimSpace(*normalized.APIKey) != "":
			item.APIKey = strings.TrimSpace(*normalized.APIKey)
		case kindChanged:
			// Never carry one provider's credential to another provider.
			item.APIKey = ""
		}
		state.connections[index] = item
	}
	if err := persistAIConnectionState(ctx, tx, state); err != nil {
		return SettingsView{}, err
	}
	if err := tx.Commit(); err != nil {
		return SettingsView{}, err
	}
	return s.GetSettings(ctx, actor)
}

// DeleteAIConnection removes one connection; deleting the active one activates
// the first remaining connection.
func (s *Store) DeleteAIConnection(ctx context.Context, actor, connectionID string) (SettingsView, error) {
	if strings.TrimSpace(actor) == "" {
		return SettingsView{}, errors.New("actor required")
	}
	connectionID = strings.TrimSpace(connectionID)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SettingsView{}, err
	}
	defer tx.Rollback()
	state, err := loadAIConnectionStateTx(ctx, tx)
	if err != nil {
		return SettingsView{}, err
	}
	index := -1
	for i, item := range state.connections {
		if item.ID == connectionID {
			index = i
			break
		}
	}
	if index < 0 {
		return SettingsView{}, ErrAIConnectionNotFound
	}
	state.connections = append(state.connections[:index], state.connections[index+1:]...)
	if state.activeID == connectionID {
		state.activeID = ""
		if len(state.connections) > 0 {
			state.activeID = state.connections[0].ID
		}
	}
	if err := persistAIConnectionState(ctx, tx, state); err != nil {
		return SettingsView{}, err
	}
	if err := tx.Commit(); err != nil {
		return SettingsView{}, err
	}
	return s.GetSettings(ctx, actor)
}

// ActivateAIConnection makes one saved connection the preferred one.
func (s *Store) ActivateAIConnection(ctx context.Context, actor, connectionID string) (SettingsView, error) {
	if strings.TrimSpace(actor) == "" {
		return SettingsView{}, errors.New("actor required")
	}
	connectionID = strings.TrimSpace(connectionID)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SettingsView{}, err
	}
	defer tx.Rollback()
	state, err := loadAIConnectionStateTx(ctx, tx)
	if err != nil {
		return SettingsView{}, err
	}
	found := false
	for _, item := range state.connections {
		if item.ID == connectionID {
			found = true
			break
		}
	}
	if !found {
		return SettingsView{}, ErrAIConnectionNotFound
	}
	state.activeID = connectionID
	if err := persistAIConnectionState(ctx, tx, state); err != nil {
		return SettingsView{}, err
	}
	if err := tx.Commit(); err != nil {
		return SettingsView{}, err
	}
	return s.GetSettings(ctx, actor)
}
