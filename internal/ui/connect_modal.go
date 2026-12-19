package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"mikrotik-tui/internal/ros"
)

// ConnectModal is the WinBox-style dialog for direct SSH or Jump SSH via another MikroTik.
type ConnectModal struct {
	Open          bool
	JumpParentID  int    // 0 = direct connection, >0 = tunnel through that window ID
	JumpParentLbl string // display label of parent router
	Fields        []textinput.Model
	ActiveField   int
	Insecure      bool
	Connecting    bool
	ErrMsg        string
}

const (
	fieldHost = iota
	fieldPort
	fieldUser
	fieldPass
	fieldKey
)

func NewConnectModal() *ConnectModal {
	host := textinput.New()
	host.Placeholder = "192.168.88.1"
	host.SetValue("192.168.88.1")
	host.CharLimit = 128
	host.Width = 34

	port := textinput.New()
	port.Placeholder = "22"
	port.SetValue("22")
	port.CharLimit = 6
	port.Width = 10

	user := textinput.New()
	user.Placeholder = "admin"
	user.SetValue("admin")
	user.CharLimit = 64
	user.Width = 24

	pass := textinput.New()
	pass.Placeholder = "(password)"
	pass.EchoMode = textinput.EchoPassword
	pass.EchoCharacter = '•'
	pass.CharLimit = 128
	pass.Width = 24

	key := textinput.New()
	key.Placeholder = "optional ~/.ssh/id_ed25519"
	key.CharLimit = 256
	key.Width = 34

	return &ConnectModal{
		Fields:   []textinput.Model{host, port, user, pass, key},
		Insecure: true,
	}
}

func (m *ConnectModal) OpenDirect(prefillHost string) {
	m.Open = true
	m.JumpParentID = 0
	m.JumpParentLbl = ""
	m.ErrMsg = ""
	m.Connecting = false
	if strings.TrimSpace(prefillHost) != "" {
		m.Fields[fieldHost].SetValue(strings.TrimSpace(prefillHost))
	}
	m.SetFocus(fieldHost)
}

func (m *ConnectModal) OpenJump(parent *RouterWindow, prefillHost, prefillLabel string) {
	m.Open = true
	m.JumpParentID = parent.ID
	m.JumpParentLbl = fmt.Sprintf("%s (%s)", parent.Client.Identity(), parent.Client.Host())
	if prefillLabel != "" {
		m.JumpParentLbl = fmt.Sprintf("%s → %s", parent.Client.Identity(), prefillLabel)
	}
	m.ErrMsg = ""
	m.Connecting = false
	if strings.TrimSpace(prefillHost) != "" {
		m.Fields[fieldHost].SetValue(strings.TrimSpace(prefillHost))
	} else {
		m.Fields[fieldHost].SetValue("")
	}
	m.SetFocus(fieldHost)
}

func (m *ConnectModal) SetFocus(idx int) {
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

func (m *ConnectModal) Config(demo bool) ros.ConnectConfig {
	return ros.ConnectConfig{
		Host:     strings.TrimSpace(m.Fields[fieldHost].Value()),
		Port:     strings.TrimSpace(m.Fields[fieldPort].Value()),
		User:     strings.TrimSpace(m.Fields[fieldUser].Value()),
		Password: m.Fields[fieldPass].Value(),
		KeyPath:  strings.TrimSpace(m.Fields[fieldKey].Value()),
		Insecure: m.Insecure,
		Demo:     demo,
	}
}

func (m *ConnectModal) Update(msg tea.Msg) tea.Cmd {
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

type connectResultMsg struct {
	client     ros.Client
	parentName string
	savedID    string
	err        error
}

func dialDirectCmd(cfg ros.ConnectConfig, savedID string) tea.Cmd {
	return func() tea.Msg {
		c, err := ros.Connect(cfg)
		return connectResultMsg{
			client:  c,
			savedID: savedID,
			err:     err,
		}
	}
}

func dialJumpCmd(parent ros.Client, cfg ros.ConnectConfig, savedID string) tea.Cmd {
	parentName := parent.Identity()
	return func() tea.Msg {
		c, err := parent.DialJump(cfg)
		return connectResultMsg{
			client:     c,
			parentName: parentName,
			savedID:    savedID,
			err:        err,
		}
	}
}

// dialChainCmd connects through one or more hops in sequence.
// If existingParent is non-nil, it starts jumping from that already-open SSH client.
func dialChainCmd(existingParent ros.Client, configs []ros.ConnectConfig, savedID string) tea.Cmd {
	return func() tea.Msg {
		if len(configs) == 0 {
			return connectResultMsg{err: fmt.Errorf("empty connection chain")}
		}
		var cur ros.Client = existingParent
		var parentName string
		if cur != nil {
			parentName = cur.Identity()
		}
		var owned []ros.Client
		for i, cfg := range configs {
			var next ros.Client
			var err error
			if cur == nil {
				next, err = ros.Connect(cfg)
			} else {
				parentName = cur.Identity()
				next, err = cur.DialJump(cfg)
			}
			if err != nil {
				for _, oc := range owned {
					_ = oc.Close()
				}
				return connectResultMsg{err: err}
			}
			if i < len(configs)-1 {
				owned = append(owned, next)
			}
			cur = next
		}
		return connectResultMsg{
			client:     cur,
			parentName: parentName,
			savedID:    savedID,
		}
	}
}
