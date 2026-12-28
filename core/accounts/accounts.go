package accounts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hasdev/forge-ade/core/fsutil"
)

const (
	ProviderAntigravity = "antigravity"
	ProviderClaude      = "claude"
	ProviderCodex       = "codex"
	ProviderGrok        = "grok"
	ProviderZAI         = "zai"
)

// AllProviders lists the supported multi-account CLI agent providers.
var AllProviders = []string{ProviderAntigravity, ProviderClaude, ProviderCodex, ProviderGrok}

// UsageBar represents one quota bar reported for an account.
type UsageBar struct {
	Label        string    `json:"label"`
	UsedPct      float64   `json:"usedPct,omitempty"`
	RemainingPct float64   `json:"remainingPct,omitempty"`
	ResetText    string    `json:"resetText,omitempty"`
	CheckedAt    time.Time `json:"checkedAt"`
}

// Account represents one Google/Claude/ChatGPT login or API-key profile for an agent/provider.
type Account struct {
	ID           string     `json:"id"`
	Provider     string     `json:"provider"`
	Name         string     `json:"name"`
	IsDefault    bool       `json:"isDefault,omitempty"`
	SignedIn     bool       `json:"signedIn"`
	AuthMethod   string     `json:"authMethod,omitempty"`
	Plan         string     `json:"plan,omitempty"`
	HomeDir      string     `json:"homeDir,omitempty"`
	BaseURL      string     `json:"baseUrl,omitempty"`
	APIKey       string     `json:"apiKey,omitempty"`
	Limited      bool       `json:"limited,omitempty"`
	LimitReason  string     `json:"limitReason,omitempty"`
	LimitResetAt *time.Time `json:"limitResetAt,omitempty"`
	UsageBars    []UsageBar `json:"usageBars,omitempty"`
	UsageMessage string     `json:"usageMessage,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

type persistedState struct {
	Accounts        []Account                    `json:"accounts"`
	DefaultIDs      map[string]string            `json:"defaultIds,omitempty"`      // provider -> accountID
	ProjectAccounts map[string]map[string]string `json:"projectAccounts,omitempty"` // projectPath -> provider -> accountID
	AutoSwitch      map[string]bool              `json:"autoSwitch,omitempty"`      // provider -> enabled
}

// Manager persists multi-account profiles and project bindings in accounts.json.
type Manager struct {
	mu      sync.RWMutex
	dataDir string
	path    string
	state   persistedState
}

func NewManager(dataDir string) (*Manager, error) {
	m := &Manager{
		dataDir: dataDir,
		path:    filepath.Join(dataDir, "accounts.json"),
		state: persistedState{
			DefaultIDs:      make(map[string]string),
			ProjectAccounts: make(map[string]map[string]string),
			AutoSwitch:      make(map[string]bool),
		},
	}
	if raw, err := os.ReadFile(m.path); err == nil {
		_ = json.Unmarshal(raw, &m.state)
	}
	if m.state.DefaultIDs == nil {
		m.state.DefaultIDs = make(map[string]string)
	}
	if m.state.ProjectAccounts == nil {
		m.state.ProjectAccounts = make(map[string]map[string]string)
	}
	if m.state.AutoSwitch == nil {
		m.state.AutoSwitch = make(map[string]bool)
	}
	m.ensureDefaultsLocked()
	return m, nil
}

func defaultHomeForProvider(provider string) string {
	home, _ := os.UserHomeDir()
	switch provider {
	case ProviderAntigravity:
		if v := strings.TrimSpace(os.Getenv("GEMINI_HOME")); v != "" {
			return v
		}
		return filepath.Join(home, ".gemini")
	case ProviderClaude:
		if v := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); v != "" {
			return v
		}
		return filepath.Join(home, ".claude")
	case ProviderCodex:
		if v := strings.TrimSpace(os.Getenv("CODEX_HOME")); v != "" {
			return v
		}
		return filepath.Join(home, ".codex")
	case ProviderGrok:
		if v := strings.TrimSpace(os.Getenv("GROK_HOME")); v != "" {
			return v
		}
		return filepath.Join(home, ".grok")
	default:
		return ""
	}
}

func (m *Manager) ensureDefaultsLocked() {
	hasDefault := map[string]bool{}
	for i := range m.state.Accounts {
		a := &m.state.Accounts[i]
		if a.ID == "default-"+a.Provider || a.IsDefault {
			hasDefault[a.Provider] = true
			if a.HomeDir == "" {
				a.HomeDir = defaultHomeForProvider(a.Provider)
			}
		}
	}
	changed := false
	for _, p := range AllProviders {
		if !hasDefault[p] {
			defID := "default-" + p
			signed := false
			if hd := defaultHomeForProvider(p); hd != "" {
				if _, err := os.Stat(hd); err == nil {
					signed = true
				}
			}
			m.state.Accounts = append(m.state.Accounts, Account{
				ID:        defID,
				Provider:  p,
				Name:      "Default",
				IsDefault: true,
				SignedIn:  signed,
				HomeDir:   defaultHomeForProvider(p),
				CreatedAt: time.Now(),
			})
			if m.state.DefaultIDs[p] == "" {
				m.state.DefaultIDs[p] = defID
			}
			changed = true
		}
	}
	if changed {
		m.persistLocked()
	}
}

func (m *Manager) persistLocked() {
	if data, err := json.MarshalIndent(m.state, "", "  "); err == nil {
		_ = fsutil.WriteFileAtomic(m.path, data, 0o600)
	}
}

func (m *Manager) List(provider string) []Account {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Account
	for _, a := range m.state.Accounts {
		if provider == "" || a.Provider == provider {
			out = append(out, a)
		}
	}
	return out
}

func (m *Manager) Get(id string) (Account, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, a := range m.state.Accounts {
		if a.ID == id {
			return a, true
		}
	}
	return Account{}, false
}

func (m *Manager) Add(provider, name, authMethod string) (Account, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Account{}, fmt.Errorf("account name is required")
	}
	id := "acc-" + uuid.New().String()[:8]
	homeDir := filepath.Join(m.dataDir, "accounts", provider, id)
	if err := os.MkdirAll(homeDir, 0o700); err != nil {
		return Account{}, err
	}
	acc := Account{
		ID:         id,
		Provider:   provider,
		Name:       name,
		SignedIn:   false,
		AuthMethod: authMethod,
		HomeDir:    homeDir,
		CreatedAt:  time.Now(),
	}
	m.mu.Lock()
	m.state.Accounts = append(m.state.Accounts, acc)
	m.persistLocked()
	m.mu.Unlock()
	return acc, nil
}

// AddAPIKey adds an API-key-backed account (such as Zhipu / Z.AI Coding Plan).
func (m *Manager) AddAPIKey(provider, name, baseURL, apiKey, plan string) (Account, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Account{}, fmt.Errorf("account name is required")
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return Account{}, fmt.Errorf("API key is required")
	}
	baseURL = strings.TrimSpace(baseURL)
	id := "acc-" + uuid.New().String()[:8]
	acc := Account{
		ID:         id,
		Provider:   provider,
		Name:       name,
		SignedIn:   true,
		AuthMethod: "api_key",
		Plan:       strings.TrimSpace(plan),
		BaseURL:    baseURL,
		APIKey:     apiKey,
		CreatedAt:  time.Now(),
	}
	m.mu.Lock()
	m.state.Accounts = append(m.state.Accounts, acc)
	if m.state.DefaultIDs[provider] == "" {
		m.state.DefaultIDs[provider] = id
	}
	m.persistLocked()
	m.mu.Unlock()
	return acc, nil
}

// UpdateCredentials updates the BaseURL and APIKey for an API-key-backed account.
func (m *Manager) UpdateCredentials(id, baseURL, apiKey, plan string) error {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return fmt.Errorf("API key is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.state.Accounts {
		if m.state.Accounts[i].ID == id {
			m.state.Accounts[i].BaseURL = strings.TrimSpace(baseURL)
			m.state.Accounts[i].APIKey = apiKey
			m.state.Accounts[i].SignedIn = true
			if strings.TrimSpace(plan) != "" {
				m.state.Accounts[i].Plan = strings.TrimSpace(plan)
			}
			m.persistLocked()
			return nil
		}
	}
	return fmt.Errorf("account %s not found", id)
}

func (m *Manager) Rename(id, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("account name is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.state.Accounts {
		if m.state.Accounts[i].ID == id {
			m.state.Accounts[i].Name = newName
			m.persistLocked()
			return nil
		}
	}
	return fmt.Errorf("account %s not found", id)
}

func (m *Manager) SetDefault(provider, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	for _, a := range m.state.Accounts {
		if a.ID == id && a.Provider == provider {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("account %s not found for %s", id, provider)
	}
	m.state.DefaultIDs[provider] = id
	m.persistLocked()
	return nil
}

func (m *Manager) DefaultID(provider string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if id := m.state.DefaultIDs[provider]; id != "" {
		return id
	}
	return "default-" + provider
}

func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, a := range m.state.Accounts {
		if a.ID == id {
			if a.IsDefault {
				return fmt.Errorf("cannot remove Default account")
			}
			prov := a.Provider
			m.state.Accounts = append(m.state.Accounts[:i], m.state.Accounts[i+1:]...)
			if m.state.DefaultIDs[prov] == id {
				m.state.DefaultIDs[prov] = ""
				for _, rem := range m.state.Accounts {
					if rem.Provider == prov {
						m.state.DefaultIDs[prov] = rem.ID
						break
					}
				}
				if m.state.DefaultIDs[prov] == "" && prov != ProviderZAI {
					m.state.DefaultIDs[prov] = "default-" + prov
				}
			}
			for _, projMap := range m.state.ProjectAccounts {
				if projMap[prov] == id {
					delete(projMap, prov)
				}
			}
			m.persistLocked()
			return nil
		}
	}
	return fmt.Errorf("account %s not found", id)
}

func (m *Manager) SetSignedIn(id string, signedIn bool, plan string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.state.Accounts {
		if m.state.Accounts[i].ID == id {
			m.state.Accounts[i].SignedIn = signedIn
			if plan != "" {
				m.state.Accounts[i].Plan = plan
			}
			if !signedIn {
				m.state.Accounts[i].UsageBars = nil
				m.state.Accounts[i].UsageMessage = ""
			}
			m.persistLocked()
			return nil
		}
	}
	return fmt.Errorf("account %s not found", id)
}

func (m *Manager) SetUsage(id, plan, msg string, bars []UsageBar) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.state.Accounts {
		if m.state.Accounts[i].ID == id {
			if plan != "" {
				m.state.Accounts[i].Plan = plan
			}
			m.state.Accounts[i].UsageMessage = msg
			m.state.Accounts[i].UsageBars = bars
			m.persistLocked()
			return
		}
	}
}

func (m *Manager) MarkLimited(id, reason string, resetAt *time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.state.Accounts {
		if m.state.Accounts[i].ID == id {
			m.state.Accounts[i].Limited = true
			m.state.Accounts[i].LimitReason = reason
			m.state.Accounts[i].LimitResetAt = resetAt
			m.persistLocked()
			return
		}
	}
}

func (m *Manager) ClearLimit(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.state.Accounts {
		if m.state.Accounts[i].ID == id {
			m.state.Accounts[i].Limited = false
			m.state.Accounts[i].LimitReason = ""
			m.state.Accounts[i].LimitResetAt = nil
			m.persistLocked()
			return
		}
	}
}

func (m *Manager) SetProjectAccount(projectPath, provider, accountID string) {
	if projectPath == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.ProjectAccounts[projectPath] == nil {
		m.state.ProjectAccounts[projectPath] = make(map[string]string)
	}
	if accountID == "" || accountID == "follow_default" {
		delete(m.state.ProjectAccounts[projectPath], provider)
	} else {
		m.state.ProjectAccounts[projectPath][provider] = accountID
	}
	m.persistLocked()
}

func (m *Manager) ProjectAccountID(projectPath, provider string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if mp := m.state.ProjectAccounts[projectPath]; mp != nil {
		return mp[provider]
	}
	return ""
}

func (m *Manager) ResolveAccountForChat(projectPath, chatAccountID, provider string) Account {
	targetID := strings.TrimSpace(chatAccountID)
	if targetID == "" {
		targetID = m.ProjectAccountID(projectPath, provider)
	}
	if targetID == "" {
		targetID = m.DefaultID(provider)
	}
	if acc, ok := m.Get(targetID); ok {
		return acc
	}
	if acc, ok := m.Get("default-" + provider); ok {
		return acc
	}
	return Account{ID: "default-" + provider, Provider: provider, Name: "Default", IsDefault: true}
}

// NextAvailableAccount returns the first signed-in, non-limited account for
// provider other than excludeID (for limit-reached switching).
func (m *Manager) NextAvailableAccount(provider, excludeID string) (Account, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now()
	for _, a := range m.state.Accounts {
		if a.Provider != provider || a.ID == excludeID || !a.SignedIn {
			continue
		}
		if a.Limited && (a.LimitResetAt == nil || now.Before(*a.LimitResetAt)) {
			continue
		}
		return a, true
	}
	return Account{}, false
}

func (m *Manager) AutoSwitchEnabled(provider string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.state.AutoSwitch[provider]
}

func (m *Manager) SetAutoSwitch(provider string, enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.AutoSwitch[provider] = enabled
	m.persistLocked()
}

// EnvForAccount returns the isolated home/config or API-key environment variables
// for an account (or empty map for Default CLI accounts).
func (m *Manager) EnvForAccount(provider, accountID string) map[string]string {
	acc, ok := m.Get(accountID)
	if !ok {
		return nil
	}
	if acc.AuthMethod == "api_key" || provider == ProviderZAI {
		if strings.TrimSpace(acc.APIKey) == "" {
			return nil
		}
		env := map[string]string{
			"ZAI_API_KEY":   acc.APIKey,
			"ZHIPU_API_KEY": acc.APIKey,
		}
		if strings.TrimSpace(acc.BaseURL) != "" {
			env["ZAI_BASE_URL"] = acc.BaseURL
		}
		return env
	}
	if acc.IsDefault || acc.HomeDir == "" {
		return nil
	}
	switch provider {
	case ProviderAntigravity:
		return map[string]string{"GEMINI_HOME": acc.HomeDir}
	case ProviderClaude:
		return map[string]string{"CLAUDE_CONFIG_DIR": acc.HomeDir}
	case ProviderCodex:
		return map[string]string{"CODEX_HOME": acc.HomeDir}
	case ProviderGrok:
		return map[string]string{"GROK_HOME": acc.HomeDir}
	default:
		return nil
	}
}

// ProviderForAgentID maps an ACP agent ID (e.g. "agy", "claude", "codex", "zai") to
// its multi-account provider key.
func ProviderForAgentID(agentID string) string {
	id := strings.ToLower(strings.TrimSpace(agentID))
	switch {
	case strings.Contains(id, "agy") || strings.Contains(id, "antigravity") || strings.Contains(id, "gemini"):
		return ProviderAntigravity
	case strings.Contains(id, "claude"):
		return ProviderClaude
	case strings.Contains(id, "codex"):
		return ProviderCodex
	case strings.Contains(id, "grok"):
		return ProviderGrok
	case strings.Contains(id, "zai") || strings.Contains(id, "zhipu") || strings.Contains(id, "glm"):
		return ProviderZAI
	default:
		return ""
	}
}
