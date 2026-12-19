package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"mikrotik-tui/internal/ros"
)

// FocusPane tracks keyboard focus inside a router window.
type FocusPane int

const (
	FocusSidebar FocusPane = iota
	FocusContent
	FocusInput
)

// RouterWindow represents one open MikroTik management window (tab).
type RouterWindow struct {
	ID         int
	Client     ros.Client
	ParentName string // empty if direct connection

	Menu        []ros.MenuItem
	MenuIdx     int // index into Menu (only selectable items)
	MenuScrollY int // scroll offset for sidebar so menu is never trimmed
	ActiveView  ros.ViewID
	Focus       FocusPane
	Table       ros.TableData
	RawOutput   string
	KVData      [][2]string
	SelectedRow int
	ScrollY     int
	Loading     bool
	LastErr     string
	LastRefresh time.Time

	FilterInput   textinput.Model
	PingInput     textinput.Model
	TerminalInput textinput.Model
	TermHistory   []string
	TermLog       []string
	LastClickRow  int
	LastClickTime time.Time
}

func NewRouterWindow(id int, client ros.Client, parentName string) *RouterWindow {
	filter := textinput.New()
	filter.Placeholder = "filter rows..."
	filter.CharLimit = 80
	filter.Width = 24

	pingIn := textinput.New()
	pingIn.Placeholder = "8.8.8.8"
	pingIn.SetValue("8.8.8.8")
	pingIn.CharLimit = 64
	pingIn.Width = 24

	termIn := textinput.New()
	termIn.Placeholder = "type RouterOS command, e.g. /ip address print"
	termIn.CharLimit = 256
	termIn.Width = 56

	w := &RouterWindow{
		ID:            id,
		Client:        client,
		ParentName:    parentName,
		Menu:          ros.DefaultMenu(),
		MenuIdx:       0,
		ActiveView:    ros.ViewDashboard,
		Focus:         FocusSidebar,
		FilterInput:   filter,
		PingInput:     pingIn,
		TerminalInput: termIn,
		LastClickRow:  -1,
		TermLog: []string{
			fmt.Sprintf("Connected to %s (%s) as %s", client.Identity(), client.Host(), client.User()),
			fmt.Sprintf("Hop chain: %s", strings.Join(client.HopChain(), " → ")),
			"Type any RouterOS command below and press Enter.",
		},
	}
	return w
}

func (w *RouterWindow) TabTitle() string {
	name := w.Client.Identity()
	if name == "" {
		name = w.Client.Host()
	}
	if w.ParentName != "" {
		return fmt.Sprintf("%d:%s ⤳", w.ID, name)
	}
	return fmt.Sprintf("%d:%s", w.ID, name)
}

func (w *RouterWindow) MoveMenu(delta int) {
	if len(w.Menu) == 0 {
		return
	}
	idx := w.MenuIdx
	for step := 0; step < len(w.Menu); step++ {
		idx += delta
		if idx < 0 {
			idx = len(w.Menu) - 1
		}
		if idx >= len(w.Menu) {
			idx = 0
		}
		if !w.Menu[idx].IsHeader {
			w.MenuIdx = idx
			return
		}
	}
}

func (w *RouterWindow) FilteredRows() []map[string]string {
	q := strings.ToLower(strings.TrimSpace(w.FilterInput.Value()))
	if q == "" {
		return w.Table.Rows
	}
	var out []map[string]string
	for _, row := range w.Table.Rows {
		matched := false
		for _, v := range row {
			if strings.Contains(strings.ToLower(v), q) {
				matched = true
				break
			}
		}
		if matched {
			out = append(out, row)
		}
	}
	return out
}

func (w *RouterWindow) SelectedNeighborIP() (string, string) {
	if w.ActiveView != ros.ViewNeighbors {
		return "", ""
	}
	rows := w.FilteredRows()
	if w.SelectedRow < 0 || w.SelectedRow >= len(rows) {
		return "", ""
	}
	r := rows[w.SelectedRow]
	ip := strings.TrimSpace(r["address"])
	id := strings.TrimSpace(r["identity"])
	return ip, id
}

// commandResultMsg delivers async RouterOS command output for a specific window.
type commandResultMsg struct {
	windowID int
	view     ros.ViewID
	cmd      string
	output   string
	err      error
}

func fetchViewCmd(w *RouterWindow, view ros.ViewID, customCmd string) tea.Cmd {
	client := w.Client
	winID := w.ID
	cmdStr := customCmd
	if cmdStr == "" {
		item, ok := ros.FindMenuItem(view)
		if !ok || item.Command == "" {
			return nil
		}
		cmdStr = item.Command
	}

	return func() tea.Msg {
		out, err := client.Run(cmdStr)
		return commandResultMsg{
			windowID: winID,
			view:     view,
			cmd:      cmdStr,
			output:   out,
			err:      err,
		}
	}
}
