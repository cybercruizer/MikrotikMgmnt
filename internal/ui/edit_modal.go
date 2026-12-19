package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"mikrotik-tui/internal/ros"
)

// EditModal is a WinBox-style property editor for a selected RouterOS table row or singleton (like Identity).
type EditModal struct {
	Open        bool
	IsAdd       bool
	WindowID    int
	View        ros.ViewID
	Title       string
	SetCommand  string
	RowIdx      string
	IsDisabled  bool
	SupportsTog bool
	Keys        []string
	Original    []string
	Inputs      []textinput.Model
	ActiveField int
	ScrollY     int
	Saving      bool
	ErrMsg      string
}

func NewEditModal() *EditModal {
	return &EditModal{}
}

// OpenRow populates the editor with editable columns of a RouterOS row.
func (m *EditModal) OpenRow(winID int, view ros.ViewID, item ros.MenuItem, row map[string]string) {
	m.Open = true
	m.IsAdd = false
	m.WindowID = winID
	m.View = view
	m.SetCommand = item.SetCommand
	m.RowIdx = strings.TrimSpace(row["#"])
	flags := strings.TrimSpace(row["flags"])
	m.IsDisabled = strings.Contains(flags, "X")
	m.SupportsTog = m.RowIdx != "" && item.SetCommand != ""
	m.Title = fmt.Sprintf("✎ Edit %s [#%s]", item.Label, m.RowIdx)
	m.Saving = false
	m.ErrMsg = ""
	m.ScrollY = 0

	// Order keys: preferred columns first, then any remaining keys sorted
	seen := map[string]bool{"#": true, "flags": true}
	var keys []string
	for _, c := range item.Columns {
		if seen[c] {
			continue
		}
		keys = append(keys, c)
		seen[c] = true
	}
	var extras []string
	for k := range row {
		if !seen[k] {
			extras = append(extras, k)
		}
	}
	sort.Strings(extras)
	keys = append(keys, extras...)

	// Ensure "comment" is always editable on set-able RouterOS items
	if !seen["comment"] {
		keys = append(keys, "comment")
	}

	m.Keys = keys
	m.Original = make([]string, len(keys))
	m.Inputs = make([]textinput.Model, len(keys))
	for i, k := range keys {
		val := row[k]
		m.Original[i] = val
		ti := textinput.New()
		ti.SetValue(val)
		ti.Placeholder = "(empty)"
		ti.CharLimit = 256
		ti.Width = 36
		m.Inputs[i] = ti
	}
	m.SetFocus(0)
}

// OpenAdd populates the modal for creating a new RouterOS item (e.g. /ip address add).
func (m *EditModal) OpenAdd(winID int, view ros.ViewID, item ros.MenuItem) {
	m.Open = true
	m.IsAdd = true
	m.WindowID = winID
	m.View = view
	m.SetCommand = item.AddCommand
	m.RowIdx = ""
	m.IsDisabled = false
	m.SupportsTog = false
	lbl := item.AddLabel
	if lbl == "" {
		lbl = item.Label
	}
	m.Title = fmt.Sprintf("+ Add %s", lbl)
	m.Saving = false
	m.ErrMsg = ""
	m.ScrollY = 0

	m.Keys = append([]string{}, item.AddFields...)
	m.Original = make([]string, len(m.Keys))
	m.Inputs = make([]textinput.Model, len(m.Keys))
	for i, k := range m.Keys {
		ti := textinput.New()
		ti.Placeholder = "enter " + k
		ti.CharLimit = 256
		ti.Width = 36
		if k == "password" {
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
		}
		m.Inputs[i] = ti
	}
	m.SetFocus(0)
}

// OpenIdentity opens the editor for `/system identity set name=...`.
func (m *EditModal) OpenIdentity(winID int, view ros.ViewID, currentName string) {
	m.Open = true
	m.IsAdd = false
	m.WindowID = winID
	m.View = view
	m.SetCommand = "/system identity set"
	m.RowIdx = ""
	m.IsDisabled = false
	m.SupportsTog = false
	m.Title = "✎ Edit System Identity"
	m.Saving = false
	m.ErrMsg = ""
	m.ScrollY = 0

	ti := textinput.New()
	ti.SetValue(currentName)
	ti.Placeholder = "MikroTik"
	ti.CharLimit = 64
	ti.Width = 36

	m.Keys = []string{"name"}
	m.Original = []string{currentName}
	m.Inputs = []textinput.Model{ti}
	m.SetFocus(0)
}

func (m *EditModal) SetFocus(idx int) {
	if len(m.Inputs) == 0 {
		return
	}
	if idx < 0 {
		idx = len(m.Inputs) - 1
	}
	if idx >= len(m.Inputs) {
		idx = 0
	}
	m.ActiveField = idx
	for i := range m.Inputs {
		if i == idx {
			m.Inputs[i].Focus()
		} else {
			m.Inputs[i].Blur()
		}
	}
}

func (m *EditModal) ChangedPairs() [][2]string {
	var changes [][2]string
	for i, k := range m.Keys {
		cur := m.Inputs[i].Value()
		if cur != m.Original[i] {
			changes = append(changes, [2]string{k, cur})
		}
	}
	return changes
}

func (m *EditModal) BuildCommand() (string, error) {
	if m.IsAdd {
		var vals [][2]string
		for i, k := range m.Keys {
			vals = append(vals, [2]string{k, m.Inputs[i].Value()})
		}
		return ros.BuildAddCommand(m.SetCommand, vals)
	}
	return ros.BuildSetCommand(m.SetCommand, m.RowIdx, m.ChangedPairs())
}

func (m *EditModal) BuildToggleCommand() (string, error) {
	if !m.SupportsTog {
		return "", fmt.Errorf("toggle not supported for this item")
	}
	newVal := "yes"
	if m.IsDisabled {
		newVal = "no"
	}
	return ros.BuildSetCommand(m.SetCommand, m.RowIdx, [][2]string{{"disabled", newVal}})
}

func (m *EditModal) Update(msg tea.Msg) tea.Cmd {
	if m.ActiveField < 0 || m.ActiveField >= len(m.Inputs) {
		return nil
	}
	var cmd tea.Cmd
	m.Inputs[m.ActiveField], cmd = m.Inputs[m.ActiveField].Update(msg)
	return cmd
}

type applyEditResultMsg struct {
	windowID    int
	view        ros.ViewID
	cmd         string
	newIdentity string
	err         error
}

func applyEditCmd(client ros.Client, winID int, view ros.ViewID, cmdStr string, newIdentity string) tea.Cmd {
	return func() tea.Msg {
		_, err := client.Run(cmdStr)
		return applyEditResultMsg{
			windowID:    winID,
			view:        view,
			cmd:         cmdStr,
			newIdentity: newIdentity,
			err:         err,
		}
	}
}
