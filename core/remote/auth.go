package remote

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	ErrDeviceNotFound = errors.New("device not found")
	ErrInvalidRole    = errors.New("invalid role: must be view_only or full_control")
)

// DeviceRecord is the persisted representation of a paired remote device.
type DeviceRecord struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Role       Role       `json:"role"`
	TokenHash  string     `json:"tokenHash"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	Revoked    bool       `json:"revoked"`
}

// DeviceView is the sanitized device metadata safe to return over HTTP APIs.
type DeviceView struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Role       Role       `json:"role"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	Revoked    bool       `json:"revoked"`
}

// View returns a sanitized copy of DeviceRecord without TokenHash.
func (d DeviceRecord) View() DeviceView {
	return DeviceView{
		ID:         d.ID,
		Name:       d.Name,
		Role:       d.Role,
		CreatedAt:  d.CreatedAt,
		LastUsedAt: d.LastUsedAt,
		Revoked:    d.Revoked,
	}
}

// PairingResult holds the newly created device, plaintext token, and pairing URL.
type PairingResult struct {
	Device DeviceView `json:"device"`
	Token  string     `json:"token"`
	URL    string     `json:"url"`
}

type persistedDevices struct {
	Devices []DeviceRecord `json:"devices"`
}

// DeviceStore manages paired device tokens persisted to disk with 0600 permissions.
type DeviceStore struct {
	mu      sync.Mutex
	path    string
	devices []DeviceRecord
}

// DefaultDeviceStorePath returns ~/.forge-ade/remote_devices.json.
func DefaultDeviceStorePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".forge-ade", "remote_devices.json"), nil
}

// NewDeviceStore loads or initializes a DeviceStore at path.
// If path is empty, DefaultDeviceStorePath is used.
func NewDeviceStore(path string) (*DeviceStore, error) {
	if path == "" {
		var err error
		path, err = DefaultDeviceStorePath()
		if err != nil {
			return nil, err
		}
	}

	s := &DeviceStore{path: path}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// Path returns the backing file path for the store.
func (s *DeviceStore) Path() string {
	return s.path
}

// CreateDevice generates a new device token, persists its SHA-256 hash, and
// returns the created DeviceRecord and plaintext token. Empty role defaults to view_only.
func (s *DeviceStore) CreateDevice(name string, role Role) (DeviceRecord, string, error) {
	if role == "" {
		role = RoleViewOnly
	}
	if !role.IsValid() {
		return DeviceRecord{}, "", ErrInvalidRole
	}
	if strings.TrimSpace(name) == "" {
		name = "Remote Device"
	}

	token, err := generateToken()
	if err != nil {
		return DeviceRecord{}, "", err
	}
	id, err := generateID()
	if err != nil {
		return DeviceRecord{}, "", err
	}

	rec := DeviceRecord{
		ID:        id,
		Name:      strings.TrimSpace(name),
		Role:      role,
		TokenHash: hashTokenHex(token),
		CreatedAt: time.Now().UTC(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.devices = append(s.devices, rec)
	if err := s.saveLocked(); err != nil {
		s.devices = s.devices[:len(s.devices)-1]
		return DeviceRecord{}, "", err
	}
	return rec, token, nil
}

// CreatePairing creates a paired device token and formats the PWA pairing URL
// `https://<pwaOrigin>/#host=<url>&token=<token>`.
func (s *DeviceStore) CreatePairing(pwaOrigin, hostURL string, role Role, deviceName ...string) (PairingResult, error) {
	name := "Mobile PWA"
	if len(deviceName) > 0 && strings.TrimSpace(deviceName[0]) != "" {
		name = deviceName[0]
	}
	rec, token, err := s.CreateDevice(name, role)
	if err != nil {
		return PairingResult{}, err
	}
	return PairingResult{
		Device: rec.View(),
		Token:  token,
		URL:    BuildPairingURL(pwaOrigin, hostURL, token),
	}, nil
}

// BuildPairingURL constructs `https://<pwaOrigin>/#host=<url>&token=<token>`.
func BuildPairingURL(pwaOrigin, hostURL, token string) string {
	origin := strings.TrimSpace(pwaOrigin)
	origin = strings.TrimRight(origin, "/")
	if !strings.HasPrefix(origin, "https://") && !strings.HasPrefix(origin, "http://") {
		origin = "https://" + origin
	}
	frag := "host=" + url.QueryEscape(hostURL) + "&token=" + url.QueryEscape(token)
	return origin + "/#" + frag
}

// VerifyToken checks a plaintext bearer token against all non-revoked devices
// using constant-time comparison of SHA-256 digests.
func (s *DeviceStore) VerifyToken(token string) (DeviceRecord, bool) {
	if token == "" {
		return DeviceRecord{}, false
	}
	candidateSum := sha256.Sum256([]byte(token))

	s.mu.Lock()
	defer s.mu.Unlock()

	findMatch := func() int {
		idx := -1
		for i := range s.devices {
			rec := &s.devices[i]
			if rec.Revoked {
				continue
			}
			storedBytes, err := hex.DecodeString(rec.TokenHash)
			if err != nil || len(storedBytes) != len(candidateSum) {
				continue
			}
			if subtle.ConstantTimeCompare(candidateSum[:], storedBytes) == 1 {
				idx = i
			}
		}
		return idx
	}

	matchedIdx := findMatch()
	if matchedIdx < 0 && s.path != "" {
		if err := s.loadLocked(); err == nil {
			matchedIdx = findMatch()
		}
	}

	if matchedIdx < 0 {
		return DeviceRecord{}, false
	}

	now := time.Now().UTC()
	s.devices[matchedIdx].LastUsedAt = &now
	_ = s.saveLocked()
	return s.devices[matchedIdx], true
}

// ListDevices returns sanitized views of all registered devices.
func (s *DeviceStore) ListDevices() []DeviceView {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]DeviceView, len(s.devices))
	for i, d := range s.devices {
		out[i] = d.View()
	}
	return out
}

// RevokeDevice marks a device as revoked and persists the change.
func (s *DeviceStore) RevokeDevice(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.devices {
		if s.devices[i].ID == id {
			if s.devices[i].Revoked {
				return nil
			}
			s.devices[i].Revoked = true
			return s.saveLocked()
		}
	}
	return ErrDeviceNotFound
}

// DeleteDevice removes a device record permanently from the store.
func (s *DeviceStore) DeleteDevice(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := range s.devices {
		if s.devices[i].ID == id {
			s.devices = append(s.devices[:i], s.devices[i+1:]...)
			return s.saveLocked()
		}
	}
	return ErrDeviceNotFound
}

// ClearRevokedDevices removes all revoked device records and returns how many were removed.
func (s *DeviceStore) ClearRevokedDevices() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	kept := s.devices[:0]
	removed := 0
	for _, d := range s.devices {
		if d.Revoked {
			removed++
			continue
		}
		kept = append(kept, d)
	}
	if removed == 0 {
		return 0, nil
	}
	s.devices = kept
	if err := s.saveLocked(); err != nil {
		return 0, err
	}
	return removed, nil
}

func (s *DeviceStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *DeviceStore) loadLocked() error {

	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.devices = nil
			return nil
		}
		return fmt.Errorf("read device store: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		s.devices = nil
		return nil
	}
	var parsed persistedDevices
	if err := json.Unmarshal(data, &parsed); err != nil {
		return fmt.Errorf("decode device store: %w", err)
	}
	s.devices = parsed.Devices
	return nil
}

func (s *DeviceStore) saveLocked() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create device store dir: %w", err)
	}

	payload, err := json.MarshalIndent(persistedDevices{Devices: s.devices}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode device store: %w", err)
	}

	tmp, err := os.CreateTemp(dir, "remote_devices_*.tmp")
	if err != nil {
		return fmt.Errorf("create temp device store: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if err := tmp.Chmod(0600); err != nil {
		cleanup()
		return fmt.Errorf("chmod temp device store: %w", err)
	}
	if _, err := tmp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write temp device store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close temp device store: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("rename device store: %w", err)
	}
	if err := os.Chmod(s.path, 0600); err != nil {
		return fmt.Errorf("chmod device store: %w", err)
	}
	return nil
}

func generateToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return "fgd_" + base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

func generateID() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate device id: %w", err)
	}
	return "dev_" + hex.EncodeToString(raw[:]), nil
}

func hashTokenHex(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
