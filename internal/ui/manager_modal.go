package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"mikrotik-tui/internal/store"
)

const (
	mgrFieldName = iota
	mgrFieldHost
	mgrFieldPort
	mgrFieldUser
	mgrFieldPass
	mgrFieldKey
	mgrFieldGroup
	mgrFieldNotes
	mgrFieldCount
)

// ManagerModal manages the WinBox-style Saved Connections address book & editor.
type ManagerModal struct {
	Open          bool
	Editing       bool
	EditID        string
	Selected      int
	ScrollY       int
	FilterInput   textinput.Model
	FilterFocused bool
	Fields        []textinput.Model
	ActiveField   int
	ViaID         string
	Insecure      bool
	SavePassword  bool
	ErrMsg        string
	LastClickIdx  int
	LastClickTime time.Time
}

func NewManagerModal() *ManagerModal {
	filter := textinput.New()
	filter.Placeholder = "filter saved routers..."
	filter.CharLimit = 80
	filter.Width = 28

	mk := func(placeholder string, limit, width int, pw bool) textinput.Model {
		t := textinput.New()
		t.Placeholder = placeholder
		t.CharLimit = limit
		t.Width = width
		if pw {
			t.EchoMode = textinput.EchoPassword
			t.EchoCharacter = '•'
		}
		return t
	}

	fields := []textinput.Model{
		mk("Core-RB4011", 64, 34, false),
		mk("192.168.88.1", 128, 34, false),
		mk("22", 6, 10, false),
		mk("admin", 64, 24, false),
		mk("(optional)", 128, 24, true),
		mk("optional ~/.ssh/id_ed25519", 256, 34, false),
		mk("Core / Branch / Edge / Lab", 40, 28, false),
		mk("optional note", 120, 34, false),
	}

	return &ManagerModal{
		FilterInput:  filter,
		Fields:       fields,
		Insecure:     true,
		SavePassword: false,
		LastClickIdx: -1,
	}
}

func (m *ManagerModal) OpenList() {
	m.Open = true
	m.Editing = false
	m.ErrMsg = ""
	m.FilterFocused = false
	m.FilterInput.Blur()
}

func (m *ManagerModal) OpenNew(prefillHost, prefillPort, prefillUser, prefillPass, prefillKey string, insecure bool) {
	m.Open = true
	m.Editing = true
	m.EditID = ""
	m.ErrMsg = ""
	m.Fields[mgrFieldName].SetValue("")
	m.Fields[mgrFieldHost].SetValue(strings.TrimSpace(prefillHost))
	if strings.TrimSpace(prefillPort) == "" {
		prefillPort = "22"
	}
	m.Fields[mgrFieldPort].SetValue(strings.TrimSpace(prefillPort))
	if strings.TrimSpace(prefillUser) == "" {
		prefillUser = "admin"
	}
	m.Fields[mgrFieldUser].SetValue(strings.TrimSpace(prefillUser))
	m.Fields[mgrFieldPass].SetValue(prefillPass)
	m.Fields[mgrFieldKey].SetValue(strings.TrimSpace(prefillKey))
	m.Fields[mgrFieldGroup].SetValue("")
	m.Fields[mgrFieldNotes].SetValue("")
	m.ViaID = ""
	m.Insecure = insecure
	m.SavePassword = prefillPass != ""
	m.SetFocus(mgrFieldName)
}

func (m *ManagerModal) OpenEdit(c store.SavedConnection) {
	m.Open = true
	m.Editing = true
	m.EditID = c.ID
	m.ErrMsg = ""
	m.Fields[mgrFieldName].SetValue(c.Name)
	m.Fields[mgrFieldHost].SetValue(c.Host)
	m.Fields[mgrFieldPort].SetValue(c.PortOrDefault())
	m.Fields[mgrFieldUser].SetValue(c.UserOrDefault())
	m.Fields[mgrFieldPass].SetValue(c.Password)
	m.Fields[mgrFieldKey].SetValue(c.KeyPath)
	m.Fields[mgrFieldGroup].SetValue(c.Group)
	m.Fields[mgrFieldNotes].SetValue(c.Notes)
	m.ViaID = c.ViaID
	m.Insecure = c.Insecure
	m.SavePassword = c.SavePassword
	m.SetFocus(mgrFieldName)
}

func (m *ManagerModal) SetFocus(idx int) {
	if idx < 0 {
		idx = len(m.Fields) - 1
	}
	if idx >= len(m.Fields) {
		idx = 0
	}
	m.ActiveField = idx
	for i := range m.Fields {
		if i == idx {
			m.Fields[i].Focus()
		} else {
			m.Fields[i].Blur()
		}
	}
}

func (m *ManagerModal) CycleVia(s *store.Store) {
	var options []string
	options = append(options, "") // Direct
	for _, c := range s.Connections {
		if c.ID == m.EditID {
			continue
		}
		options = append(options, c.ID)
	}
	cur := 0
	for i, id := range options {
		if id == m.ViaID {
			cur = i
			break
		}
	}
	m.ViaID = options[(cur+1)%len(options)]
}

func (m *ManagerModal) ViaLabel(s *store.Store) string {
	if m.ViaID == "" {
		return "None (Direct SSH)"
	}
	if c, ok := s.FindByID(m.ViaID); ok {
		return fmt.Sprintf("%s (%s)", c.DisplayName(), c.Host)
	}
	return "(missing)"
}

func (m *ManagerModal) BuildConnection() (store.SavedConnection, error) {
	host := strings.TrimSpace(m.Fields[mgrFieldHost].Value())
	if host == "" {
		return store.SavedConnection{}, fmt.Errorf("Host / IP address is required")
	}
	name := strings.TrimSpace(m.Fields[mgrFieldName].Value())
	if name == "" {
		name = host
	}
	port := strings.TrimSpace(m.Fields[mgrFieldPort].Value())
	if port == "" {
		port = "22"
	}
	user := strings.TrimSpace(m.Fields[mgrFieldUser].Value())
	if user == "" {
		user = "admin"
	}
	pass := m.Fields[mgrFieldPass].Value()
	if !m.SavePassword {
		pass = ""
	}
	return store.SavedConnection{
		ID:           m.EditID,
		Name:         name,
		Host:         host,
		Port:         port,
		User:         user,
		Password:     pass,
		SavePassword: m.SavePassword,
		KeyPath:      strings.TrimSpace(m.Fields[mgrFieldKey].Value()),
		Group:        strings.TrimSpace(m.Fields[mgrFieldGroup].Value()),
		ViaID:        m.ViaID,
		Insecure:     m.Insecure,
		Notes:        strings.TrimSpace(m.Fields[mgrFieldNotes].Value()),
	}, nil
}

func (m *ManagerModal) UpdateEditor(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for i := range m.Fields {
		if i == m.ActiveField {
			var cmd tea.Cmd
			m.Fields[i], cmd = m.Fields[i].Update(msg)
			cmds = append(cmds, cmd)
		}
	}
	return tea.Batch(cmds...)
}
