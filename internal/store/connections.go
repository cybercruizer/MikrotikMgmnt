package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SavedConnection represents a bookmarked MikroTik router profile.
type SavedConnection struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Host          string `json:"host"`
	Port          string `json:"port"`
	User          string `json:"user"`
	Password      string `json:"password,omitempty"`
	SavePassword  bool   `json:"save_password,omitempty"`
	KeyPath       string `json:"key_path,omitempty"`
	Group         string `json:"group,omitempty"`
	ViaID         string `json:"via_id,omitempty"` // optional parent SavedConnection.ID for auto-jump
	Insecure      bool   `json:"insecure"`
	Notes         string `json:"notes,omitempty"`
	LastConnected string `json:"last_connected,omitempty"`
}

// DisplayName returns Name if set, otherwise Host.
func (c SavedConnection) DisplayName() string {
	if strings.TrimSpace(c.Name) != "" {
		return strings.TrimSpace(c.Name)
	}
	return strings.TrimSpace(c.Host)
}

// PortOrDefault returns Port or "22".
func (c SavedConnection) PortOrDefault() string {
	if strings.TrimSpace(c.Port) == "" {
		return "22"
	}
	return strings.TrimSpace(c.Port)
}

// UserOrDefault returns User or "admin".
func (c SavedConnection) UserOrDefault() string {
	if strings.TrimSpace(c.User) == "" {
		return "admin"
	}
	return strings.TrimSpace(c.User)
}

// Store manages saved connections persisted to disk.
type Store struct {
	Path        string
	Connections []SavedConnection
}

// DefaultPath returns the OS-appropriate config file path for saved connections.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config dir: %w", err)
	}
	return filepath.Join(dir, "mikrotik-tui", "connections.json"), nil
}

// Load reads saved connections from path. If the file does not exist, an empty store is returned.
func Load(path string) (*Store, error) {
	s := &Store{
		Path:        path,
		Connections: []SavedConnection{},
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return s, fmt.Errorf("read connections file: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, &s.Connections); err != nil {
		return s, fmt.Errorf("parse connections file: %w", err)
	}
	s.sort()
	return s, nil
}

// Save writes the current connections list to disk with 0600 permissions.
func (s *Store) Save() error {
	if s.Path == "" {
		return errors.New("connection store path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(s.Connections, "", "  ")
	if err != nil {
		return fmt.Errorf("encode connections: %w", err)
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write temp connections file: %w", err)
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace connections file: %w", err)
	}
	return nil
}

// Upsert adds a new connection (generating an ID if empty) or updates an existing one by ID.
func (s *Store) Upsert(c SavedConnection) SavedConnection {
	c.Host = strings.TrimSpace(c.Host)
	c.Port = c.PortOrDefault()
	c.User = c.UserOrDefault()
	c.Name = strings.TrimSpace(c.Name)
	c.Group = strings.TrimSpace(c.Group)
	c.KeyPath = strings.TrimSpace(c.KeyPath)
	c.Notes = strings.TrimSpace(c.Notes)
	if !c.SavePassword {
		c.Password = ""
	}
	if c.ID == "" {
		c.ID = newID()
	}

	updated := false
	for i := range s.Connections {
		if s.Connections[i].ID == c.ID {
			if c.LastConnected == "" {
				c.LastConnected = s.Connections[i].LastConnected
			}
			s.Connections[i] = c
			updated = true
			break
		}
	}
	if !updated {
		s.Connections = append(s.Connections, c)
	}
	s.sort()
	return c
}

// Delete removes a connection by ID and clears any ViaID references pointing to it.
func (s *Store) Delete(id string) bool {
	idx := -1
	for i, c := range s.Connections {
		if c.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	s.Connections = append(s.Connections[:idx], s.Connections[idx+1:]...)
	for i := range s.Connections {
		if s.Connections[i].ViaID == id {
			s.Connections[i].ViaID = ""
		}
	}
	return true
}

// FindByID returns a connection by its ID.
func (s *Store) FindByID(id string) (SavedConnection, bool) {
	for _, c := range s.Connections {
		if c.ID == id {
			return c, true
		}
	}
	return SavedConnection{}, false
}

// TouchLastConnected updates the LastConnected timestamp for the given ID.
func (s *Store) TouchLastConnected(id string) {
	now := time.Now().Format("2006-01-02 15:04")
	for i := range s.Connections {
		if s.Connections[i].ID == id {
			s.Connections[i].LastConnected = now
			return
		}
	}
}

// Filter returns connections matching query across Name, Host, User, Group, and Notes.
func (s *Store) Filter(query string) []SavedConnection {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		out := make([]SavedConnection, len(s.Connections))
		copy(out, s.Connections)
		return out
	}
	var out []SavedConnection
	for _, c := range s.Connections {
		if strings.Contains(strings.ToLower(c.Name), q) ||
			strings.Contains(strings.ToLower(c.Host), q) ||
			strings.Contains(strings.ToLower(c.User), q) ||
			strings.Contains(strings.ToLower(c.Group), q) ||
			strings.Contains(strings.ToLower(c.Notes), q) {
			out = append(out, c)
		}
	}
	return out
}

// ViaChain resolves the hop list from root to target, guarding against cycles.
func (s *Store) ViaChain(id string) ([]SavedConnection, error) {
	var rev []SavedConnection
	seen := make(map[string]bool)
	curID := id
	for curID != "" {
		if seen[curID] {
			return nil, fmt.Errorf("jump cycle detected involving connection %s", curID)
		}
		seen[curID] = true
		c, ok := s.FindByID(curID)
		if !ok {
			if len(rev) == 0 {
				return nil, fmt.Errorf("connection %s not found", curID)
			}
			break
		}
		rev = append(rev, c)
		curID = c.ViaID
	}
	// reverse to root -> ... -> target
	chain := make([]SavedConnection, len(rev))
	for i := range rev {
		chain[i] = rev[len(rev)-1-i]
	}
	return chain, nil
}

func (s *Store) sort() {
	sort.Slice(s.Connections, func(i, j int) bool {
		gi := strings.ToLower(s.Connections[i].Group)
		gj := strings.ToLower(s.Connections[j].Group)
		if gi != gj {
			return gi < gj
		}
		return strings.ToLower(s.Connections[i].DisplayName()) < strings.ToLower(s.Connections[j].DisplayName())
	})
}

func newID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
