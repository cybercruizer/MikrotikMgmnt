package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"mikrotik-tui/internal/ros"
	"mikrotik-tui/internal/store"
)

// App is the top-level Bubble Tea model hosting multiple MikroTik windows.
type App struct {
	Windows   []*RouterWindow
	ActiveIdx int
	NextWinID int
	Modal     *ConnectModal
	Manager   *ManagerModal
	Edit      *EditModal
	Store     *store.Store
	Zones     *ZoneMap
	Width     int
	Height    int
	StatusMsg string
	StartDemo bool
}

func NewApp(initialCfg ros.ConnectConfig, autoConnect bool, connStore *store.Store) *App {
	if connStore == nil {
		connStore = &store.Store{Connections: []store.SavedConnection{}}
	}
	app := &App{
		NextWinID: 1,
		Modal:     NewConnectModal(),
		Manager:   NewManagerModal(),
		Edit:      NewEditModal(),
		Store:     connStore,
		Zones:     &ZoneMap{},
		Width:     120,
		Height:    34,
		StartDemo: initialCfg.Demo,
	}

	if autoConnect {
		// Connect immediately on startup (e.g. --demo or --host passed)
		app.Modal.Open = true
		app.Modal.Connecting = true
		app.Modal.Fields[fieldHost].SetValue(initialCfg.Host)
		app.Modal.Fields[fieldPort].SetValue(initialCfg.Port)
		app.Modal.Fields[fieldUser].SetValue(initialCfg.User)
		app.Modal.Fields[fieldPass].SetValue(initialCfg.Password)
		app.Modal.Fields[fieldKey].SetValue(initialCfg.KeyPath)
		app.Modal.Insecure = initialCfg.Insecure
	} else {
		app.Modal.OpenDirect(initialCfg.Host)
		if initialCfg.Port != "" {
			app.Modal.Fields[fieldPort].SetValue(initialCfg.Port)
		}
		if initialCfg.User != "" {
			app.Modal.Fields[fieldUser].SetValue(initialCfg.User)
		}
		if initialCfg.KeyPath != "" {
			app.Modal.Fields[fieldKey].SetValue(initialCfg.KeyPath)
		}
	}

	return app
}

func (a *App) Init() tea.Cmd {
	if a.Modal.Connecting {
		cfg := a.Modal.Config(a.StartDemo)
		return dialDirectCmd(cfg, "")
	}
	return nil
}

func (a *App) ActiveWindow() *RouterWindow {
	if len(a.Windows) == 0 || a.ActiveIdx < 0 || a.ActiveIdx >= len(a.Windows) {
		return nil
	}
	return a.Windows[a.ActiveIdx]
}

func (a *App) FindWindowByID(id int) *RouterWindow {
	for _, w := range a.Windows {
		if w.ID == id {
			return w
		}
	}
	return nil
}

func (a *App) CloseAll() {
	for _, w := range a.Windows {
		_ = w.Client.Close()
	}
}

func (a *App) closeWindowAt(idx int) {
	if idx < 0 || idx >= len(a.Windows) {
		return
	}
	w := a.Windows[idx]
	_ = w.Client.Close()
	a.StatusMsg = fmt.Sprintf("Disconnected %s", w.Client.Identity())
	a.Windows = append(a.Windows[:idx], a.Windows[idx+1:]...)
	if len(a.Windows) == 0 {
		a.ActiveIdx = 0
		a.Modal.OpenDirect("")
		return
	}
	if a.ActiveIdx >= len(a.Windows) {
		a.ActiveIdx = len(a.Windows) - 1
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.Width = msg.Width
		a.Height = msg.Height
		return a, nil

	case connectResultMsg:
		a.Modal.Connecting = false
		if msg.err != nil {
			a.Modal.ErrMsg = msg.err.Error()
			return a, nil
		}
		a.Modal.Open = false
		a.Manager.Open = false
		if msg.savedID != "" {
			a.Store.TouchLastConnected(msg.savedID)
			_ = a.Store.Save()
		}
		win := NewRouterWindow(a.NextWinID, msg.client, msg.parentName)
		a.NextWinID++
		a.Windows = append(a.Windows, win)
		a.ActiveIdx = len(a.Windows) - 1
		if msg.parentName != "" {
			a.StatusMsg = fmt.Sprintf("Opened new window: %s via %s", msg.client.Identity(), msg.parentName)
		} else {
			a.StatusMsg = fmt.Sprintf("Connected to %s", msg.client.Identity())
		}
		win.Loading = true
		return a, fetchViewCmd(win, ros.ViewDashboard, "")

	case applyEditResultMsg:
		a.Edit.Saving = false
		if msg.err != nil {
			a.Edit.ErrMsg = msg.err.Error()
			return a, nil
		}
		a.Edit.Open = false
		w := a.FindWindowByID(msg.windowID)
		if w == nil {
			return a, nil
		}
		if msg.newIdentity != "" {
			w.Client.SetIdentity(msg.newIdentity)
		}
		a.StatusMsg = "Applied: " + msg.cmd
		w.Loading = true
		return a, fetchViewCmd(w, msg.view, "")

	case commandResultMsg:
		w := a.FindWindowByID(msg.windowID)
		if w == nil {
			return a, nil
		}
		w.Loading = false
		w.LastRefresh = time.Now()
		if msg.err != nil {
			w.LastErr = msg.err.Error()
			if msg.view == ros.ViewTerminal {
				w.TermLog = append(w.TermLog, fmt.Sprintf("> %s", msg.cmd), "ERROR: "+msg.err.Error())
			}
			return a, nil
		}
		w.LastErr = ""
		w.RawOutput = msg.output

		switch msg.view {
		case ros.ViewDashboard, ros.ViewResources:
			w.KVData = ros.ParseKeyValueLines(msg.output)
			// Update identity if we discover it cleanly
		case ros.ViewPing:
			w.RawOutput = msg.output
		case ros.ViewTerminal:
			w.TermLog = append(w.TermLog, fmt.Sprintf("[%s@%s] > %s", w.Client.User(), w.Client.Identity(), msg.cmd))
			for _, line := range strings.Split(strings.TrimRight(msg.output, "\n"), "\n") {
				w.TermLog = append(w.TermLog, line)
			}
			if len(w.TermLog) > 300 {
				w.TermLog = w.TermLog[len(w.TermLog)-300:]
			}
			w.ScrollY = maxInt(0, len(w.TermLog)-1)
		default:
			if item, ok := ros.FindMenuItem(msg.view); ok {
				w.Table = ros.ParseTerse(msg.output, item.Columns)
				if w.SelectedRow >= len(w.Table.Rows) {
					w.SelectedRow = maxInt(0, len(w.Table.Rows)-1)
				}
			}
		}
		return a, nil

	case tea.MouseMsg:
		return a.handleMouse(msg)

	case tea.KeyMsg:
		return a.handleKey(msg)
	}

	// Forward cursor blink / input messages
	if a.Edit.Open {
		return a, a.Edit.Update(msg)
	}
	if a.Manager.Open {
		if a.Manager.Editing {
			return a, a.Manager.UpdateEditor(msg)
		}
		if a.Manager.FilterFocused {
			var cmd tea.Cmd
			a.Manager.FilterInput, cmd = a.Manager.FilterInput.Update(msg)
			return a, cmd
		}
		return a, nil
	}
	if a.Modal.Open {
		return a, a.Modal.Update(msg)
	}
	if w := a.ActiveWindow(); w != nil && w.Focus == FocusInput {
		var cmd tea.Cmd
		switch w.ActiveView {
		case ros.ViewPing:
			w.PingInput, cmd = w.PingInput.Update(msg)
		case ros.ViewTerminal:
			w.TerminalInput, cmd = w.TerminalInput.Update(msg)
		default:
			w.FilterInput, cmd = w.FilterInput.Update(msg)
		}
		return a, cmd
	}
	return a, nil
}

func (a *App) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Wheel scroll
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		if a.Modal.Open {
			return a, nil
		}
		w := a.ActiveWindow()
		if w == nil {
			return a, nil
		}
		delta := 3
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -3
		}
		if msg.X < sidebarWidth() {
			step := 1
			if delta < 0 {
				step = -1
			}
			w.MoveMenu(step)
			return a, nil
		}
		if w.ActiveView == ros.ViewTerminal {
			w.ScrollY = clampInt(w.ScrollY+delta, 0, maxInt(0, len(w.TermLog)-1))
			return a, nil
		}
		rows := w.FilteredRows()
		if len(rows) > 0 {
			w.SelectedRow = clampInt(w.SelectedRow+delta, 0, len(rows)-1)
			w.ScrollY = clampInt(w.ScrollY+delta, 0, maxInt(0, len(rows)-1))
		}
		return a, nil
	}

	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return a, nil
	}

	hz, ok := a.Zones.Hit(msg.X, msg.Y)
	if !ok {
		return a, nil
	}

	switch hz.kind {
	case ZoneTab:
		if hz.index >= 0 && hz.index < len(a.Windows) {
			a.ActiveIdx = hz.index
			a.Modal.Open = false
			a.StatusMsg = fmt.Sprintf("Switched to %s", a.Windows[hz.index].Client.Identity())
		}
		return a, nil

	case ZoneTabClose:
		a.closeWindowAt(hz.index)
		return a, nil

	case ZoneNewConnect:
		a.Modal.OpenDirect("")
		return a, nil

	case ZoneNewJump:
		if w := a.ActiveWindow(); w != nil {
			ip, id := w.SelectedNeighborIP()
			a.Modal.OpenJump(w, ip, id)
		} else {
			a.Modal.OpenDirect("")
		}
		return a, nil

	case ZoneOpenSaved:
		a.Modal.Open = false
		a.Manager.OpenList()
		return a, nil

	case ZoneModalSaveProfile:
		if a.Modal.Open {
			cfg := a.Modal.Config(false)
			a.Modal.Open = false
			a.Manager.OpenNew(cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.KeyPath, cfg.Insecure)
		}
		return a, nil

	case ZoneMgrClose, ZoneMgrCancel:
		if a.Manager.Editing {
			a.Manager.Editing = false
			a.Manager.ErrMsg = ""
		} else {
			a.Manager.Open = false
			if len(a.Windows) == 0 {
				a.Modal.OpenDirect("")
			}
		}
		return a, nil

	case ZoneMgrAdd:
		a.Manager.OpenNew("", "22", "admin", "", "", true)
		return a, nil

	case ZoneMgrEdit:
		list := a.Store.Filter(a.Manager.FilterInput.Value())
		if a.Manager.Selected >= 0 && a.Manager.Selected < len(list) {
			a.Manager.OpenEdit(list[a.Manager.Selected])
		}
		return a, nil

	case ZoneMgrDelete:
		list := a.Store.Filter(a.Manager.FilterInput.Value())
		if a.Manager.Selected >= 0 && a.Manager.Selected < len(list) {
			target := list[a.Manager.Selected]
			a.Store.Delete(target.ID)
			if err := a.Store.Save(); err != nil {
				a.Manager.ErrMsg = err.Error()
			} else {
				a.StatusMsg = "Deleted saved connection: " + target.DisplayName()
			}
			newList := a.Store.Filter(a.Manager.FilterInput.Value())
			if a.Manager.Selected >= len(newList) {
				a.Manager.Selected = maxInt(0, len(newList)-1)
			}
		}
		return a, nil

	case ZoneMgrConnect:
		return a.connectSelectedSaved(false)

	case ZoneMgrJump:
		return a.connectSelectedSaved(true)

	case ZoneMgrRow:
		now := time.Now()
		doubleClick := hz.index == a.Manager.LastClickIdx && now.Sub(a.Manager.LastClickTime) < 450*time.Millisecond
		a.Manager.Selected = hz.index
		a.Manager.LastClickIdx = hz.index
		a.Manager.LastClickTime = now
		if doubleClick {
			return a.connectSelectedSaved(false)
		}
		return a, nil

	case ZoneMgrField:
		if a.Manager.Open && a.Manager.Editing {
			a.Manager.SetFocus(hz.index)
		}
		return a, nil

	case ZoneMgrToggleVia:
		if a.Manager.Open && a.Manager.Editing {
			a.Manager.CycleVia(a.Store)
		}
		return a, nil

	case ZoneMgrToggleSavePw:
		if a.Manager.Open && a.Manager.Editing {
			a.Manager.SavePassword = !a.Manager.SavePassword
		}
		return a, nil

	case ZoneMgrToggleInsecure:
		if a.Manager.Open && a.Manager.Editing {
			a.Manager.Insecure = !a.Manager.Insecure
		}
		return a, nil

	case ZoneMgrSave:
		return a.saveManagerEntry()

	case ZoneStatusQuit:
		a.CloseAll()
		return a, tea.Quit

	case ZoneModalField:
		if a.Modal.Open {
			a.Modal.SetFocus(hz.index)
		}
		return a, nil

	case ZoneModalToggleInsecure:
		if a.Modal.Open {
			a.Modal.Insecure = !a.Modal.Insecure
		}
		return a, nil

	case ZoneModalCancel:
		if len(a.Windows) > 0 {
			a.Modal.Open = false
		}
		return a, nil

	case ZoneModalSubmit:
		return a.submitModal(false)

	case ZoneModalDemo:
		return a.submitModal(true)

	case ZoneMenuItem:
		w := a.ActiveWindow()
		if w == nil || a.Modal.Open {
			return a, nil
		}
		w.MenuIdx = hz.index
		w.Focus = FocusSidebar
		return a.activateMenuItem(w, w.Menu[hz.index])

	case ZoneRefresh:
		w := a.ActiveWindow()
		if w == nil {
			return a, nil
		}
		w.Loading = true
		return a, fetchViewCmd(w, w.ActiveView, "")

	case ZoneJumpSelected:
		w := a.ActiveWindow()
		if w == nil {
			return a, nil
		}
		ip, id := w.SelectedNeighborIP()
		a.Modal.OpenJump(w, ip, id)
		return a, nil

	case ZoneAddOpen:
		return a.openAddForActive()

	case ZoneEditOpen:
		return a.openEditForActive()

	case ZoneEditField:
		if a.Edit.Open {
			a.Edit.SetFocus(hz.index)
		}
		return a, nil

	case ZoneEditCancel:
		a.Edit.Open = false
		a.Edit.ErrMsg = ""
		return a, nil

	case ZoneEditApply:
		return a.submitEdit(false)

	case ZoneEditToggle:
		return a.submitEdit(true)

	case ZoneTableRow:
		w := a.ActiveWindow()
		if w == nil || a.Modal.Open || a.Edit.Open {
			return a, nil
		}
		w.Focus = FocusContent
		now := time.Now()
		doubleClick := hz.index == w.LastClickRow && now.Sub(w.LastClickTime) < 450*time.Millisecond
		w.SelectedRow = hz.index
		w.LastClickRow = hz.index
		w.LastClickTime = now
		if doubleClick {
			if w.ActiveView == ros.ViewNeighbors {
				ip, id := w.SelectedNeighborIP()
				if ip != "" {
					a.Modal.OpenJump(w, ip, id)
				}
			} else {
				return a.openEditForActive()
			}
		}
		return a, nil

	case ZonePingRun:
		w := a.ActiveWindow()
		if w == nil {
			return a, nil
		}
		target := strings.TrimSpace(w.PingInput.Value())
		if target == "" {
			target = "8.8.8.8"
		}
		w.Loading = true
		return a, fetchViewCmd(w, ros.ViewPing, fmt.Sprintf("/ping %s count=4", target))

	case ZoneTerminalRun:
		w := a.ActiveWindow()
		if w == nil {
			return a, nil
		}
		return a.runTerminalCommand(w)
	}

	return a, nil
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		a.CloseAll()
		return a, tea.Quit
	}

	// Edit Value Modal keyboard handling
	if a.Edit.Open {
		switch key {
		case "esc":
			a.Edit.Open = false
			a.Edit.ErrMsg = ""
			return a, nil
		case "tab", "down":
			a.Edit.SetFocus(a.Edit.ActiveField + 1)
			return a, nil
		case "shift+tab", "up":
			a.Edit.SetFocus(a.Edit.ActiveField - 1)
			return a, nil
		case "enter", "ctrl+s":
			return a.submitEdit(false)
		case "ctrl+x":
			return a.submitEdit(true)
		default:
			return a, a.Edit.Update(msg)
		}
	}

	// Saved Connections Manager keyboard handling
	if a.Manager.Open {
		if a.Manager.Editing {
			switch key {
			case "esc":
				a.Manager.Editing = false
				a.Manager.ErrMsg = ""
				return a, nil
			case "tab", "down":
				a.Manager.SetFocus(a.Manager.ActiveField + 1)
				return a, nil
			case "shift+tab", "up":
				a.Manager.SetFocus(a.Manager.ActiveField - 1)
				return a, nil
			case "ctrl+s":
				return a.saveManagerEntry()
			case "enter":
				return a.saveManagerEntry()
			case "ctrl+j":
				a.Manager.CycleVia(a.Store)
				return a, nil
			default:
				return a, a.Manager.UpdateEditor(msg)
			}
		}

		if a.Manager.FilterFocused {
			switch key {
			case "esc", "enter":
				a.Manager.FilterFocused = false
				a.Manager.FilterInput.Blur()
				return a, nil
			default:
				var cmd tea.Cmd
				a.Manager.FilterInput, cmd = a.Manager.FilterInput.Update(msg)
				a.Manager.Selected = 0
				a.Manager.ScrollY = 0
				return a, cmd
			}
		}

		list := a.Store.Filter(a.Manager.FilterInput.Value())
		switch key {
		case "esc":
			a.Manager.Open = false
			if len(a.Windows) == 0 {
				a.Modal.OpenDirect("")
			}
			return a, nil
		case "up", "k":
			if a.Manager.Selected > 0 {
				a.Manager.Selected--
			}
			return a, nil
		case "down", "j":
			if a.Manager.Selected < len(list)-1 {
				a.Manager.Selected++
			}
			return a, nil
		case "/":
			a.Manager.FilterFocused = true
			a.Manager.FilterInput.Focus()
			return a, nil
		case "a":
			a.Manager.OpenNew("", "22", "admin", "", "", true)
			return a, nil
		case "e":
			if a.Manager.Selected >= 0 && a.Manager.Selected < len(list) {
				a.Manager.OpenEdit(list[a.Manager.Selected])
			}
			return a, nil
		case "d", "delete":
			if a.Manager.Selected >= 0 && a.Manager.Selected < len(list) {
				target := list[a.Manager.Selected]
				a.Store.Delete(target.ID)
				_ = a.Store.Save()
				a.StatusMsg = "Deleted saved connection: " + target.DisplayName()
				newList := a.Store.Filter(a.Manager.FilterInput.Value())
				if a.Manager.Selected >= len(newList) {
					a.Manager.Selected = maxInt(0, len(newList)-1)
				}
			}
			return a, nil
		case "enter":
			return a.connectSelectedSaved(false)
		case "J":
			return a.connectSelectedSaved(true)
		}
		return a, nil
	}

	// Modal keyboard handling
	if a.Modal.Open {
		switch key {
		case "esc":
			if len(a.Windows) > 0 {
				a.Modal.Open = false
			} else {
				a.CloseAll()
				return a, tea.Quit
			}
			return a, nil
		case "tab", "down":
			a.Modal.SetFocus(a.Modal.ActiveField + 1)
			return a, nil
		case "shift+tab", "up":
			a.Modal.SetFocus(a.Modal.ActiveField - 1)
			return a, nil
		case "enter":
			return a.submitModal(false)
		case "ctrl+d":
			return a.submitModal(true)
		case "ctrl+b":
			a.Modal.Open = false
			a.Manager.OpenList()
			return a, nil
		case "ctrl+s":
			cfg := a.Modal.Config(false)
			a.Modal.Open = false
			a.Manager.OpenNew(cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.KeyPath, cfg.Insecure)
			return a, nil
		default:
			return a, a.Modal.Update(msg)
		}
	}

	w := a.ActiveWindow()
	if w == nil {
		a.Modal.OpenDirect("")
		return a, nil
	}

	// Global shortcuts (even when not typing)
	switch key {
	case "ctrl+b":
		a.Modal.Open = false
		a.Manager.OpenList()
		return a, nil
	case "ctrl+n":
		ip, id := w.SelectedNeighborIP()
		a.Modal.OpenJump(w, ip, id)
		return a, nil
	case "ctrl+t":
		a.Modal.OpenDirect("")
		return a, nil
	case "ctrl+w":
		a.closeWindowAt(a.ActiveIdx)
		return a, nil
	case "ctrl+right":
		if len(a.Windows) > 1 {
			a.ActiveIdx = (a.ActiveIdx + 1) % len(a.Windows)
		}
		return a, nil
	case "ctrl+left":
		if len(a.Windows) > 1 {
			a.ActiveIdx = (a.ActiveIdx - 1 + len(a.Windows)) % len(a.Windows)
		}
		return a, nil
	}

	// Input-focused handling
	if w.Focus == FocusInput {
		switch key {
		case "esc":
			w.Focus = FocusContent
			w.FilterInput.Blur()
			w.PingInput.Blur()
			w.TerminalInput.Blur()
			return a, nil
		case "tab":
			w.Focus = FocusSidebar
			w.FilterInput.Blur()
			w.PingInput.Blur()
			w.TerminalInput.Blur()
			return a, nil
		case "enter":
			if w.ActiveView == ros.ViewPing {
				target := strings.TrimSpace(w.PingInput.Value())
				if target == "" {
					target = "8.8.8.8"
				}
				w.Loading = true
				return a, fetchViewCmd(w, ros.ViewPing, fmt.Sprintf("/ping %s count=4", target))
			}
			if w.ActiveView == ros.ViewTerminal {
				return a.runTerminalCommand(w)
			}
			w.Focus = FocusContent
			w.FilterInput.Blur()
			return a, nil
		default:
			var cmd tea.Cmd
			switch w.ActiveView {
			case ros.ViewPing:
				w.PingInput, cmd = w.PingInput.Update(msg)
			case ros.ViewTerminal:
				w.TerminalInput, cmd = w.TerminalInput.Update(msg)
			default:
				w.FilterInput, cmd = w.FilterInput.Update(msg)
				w.SelectedRow = 0
				w.ScrollY = 0
			}
			return a, cmd
		}
	}

	// Normal navigation shortcuts
	switch key {
	case "q":
		a.CloseAll()
		return a, tea.Quit
	case "f2", "alt+m", "left", "h":
		w.Focus = FocusSidebar
		w.FilterInput.Blur()
		w.PingInput.Blur()
		w.TerminalInput.Blur()
		a.StatusMsg = "Focus: Menu"
		return a, nil
	case "f3", "alt+c", "right", "l":
		w.Focus = FocusContent
		w.FilterInput.Blur()
		w.PingInput.Blur()
		w.TerminalInput.Blur()
		a.StatusMsg = "Focus: UI"
		return a, nil
	case "tab", "shift+tab":
		if w.Focus == FocusSidebar {
			w.Focus = FocusContent
			a.StatusMsg = "Focus: UI"
		} else if key == "tab" && (w.ActiveView == ros.ViewPing || w.ActiveView == ros.ViewTerminal) {
			w.Focus = FocusInput
			if w.ActiveView == ros.ViewPing {
				w.PingInput.Focus()
			} else {
				w.TerminalInput.Focus()
			}
			a.StatusMsg = "Focus: Input"
		} else {
			w.Focus = FocusSidebar
			a.StatusMsg = "Focus: Menu"
		}
		return a, nil
	case "r":
		w.Loading = true
		return a, fetchViewCmd(w, w.ActiveView, "")
	case "e":
		return a.openEditForActive()
	case "a":
		return a.openAddForActive()
	case "/":
		if w.ActiveView != ros.ViewPing && w.ActiveView != ros.ViewTerminal {
			w.Focus = FocusInput
			w.FilterInput.Focus()
		}
		return a, nil
	case "n":
		ip, id := w.SelectedNeighborIP()
		a.Modal.OpenJump(w, ip, id)
		return a, nil
	case "s":
		a.Modal.Open = false
		a.Manager.OpenList()
		return a, nil
	case "up", "k":
		if w.Focus == FocusSidebar {
			w.MoveMenu(-1)
		} else if w.ActiveView == ros.ViewTerminal {
			w.ScrollY = maxInt(0, w.ScrollY-1)
		} else {
			rows := w.FilteredRows()
			if len(rows) > 0 && w.SelectedRow > 0 {
				w.SelectedRow--
				if w.SelectedRow < w.ScrollY {
					w.ScrollY = w.SelectedRow
				}
			}
		}
		return a, nil
	case "down", "j":
		if w.Focus == FocusSidebar {
			w.MoveMenu(1)
		} else if w.ActiveView == ros.ViewTerminal {
			w.ScrollY = minInt(maxInt(0, len(w.TermLog)-1), w.ScrollY+1)
		} else {
			rows := w.FilteredRows()
			if len(rows) > 0 && w.SelectedRow < len(rows)-1 {
				w.SelectedRow++
			}
		}
		return a, nil
	case "enter":
		if w.Focus == FocusSidebar {
			return a.activateMenuItem(w, w.Menu[w.MenuIdx])
		}
		if w.Focus == FocusContent && w.ActiveView == ros.ViewNeighbors {
			ip, id := w.SelectedNeighborIP()
			if ip != "" {
				a.Modal.OpenJump(w, ip, id)
			}
		}
		return a, nil
	}

	// Quick numeric tab switch 1..9
	if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
		idx := int(key[0] - '1')
		if idx < len(a.Windows) {
			a.ActiveIdx = idx
		}
	}

	return a, nil
}

func (a *App) activateMenuItem(w *RouterWindow, item ros.MenuItem) (tea.Model, tea.Cmd) {
	if item.IsHeader {
		return a, nil
	}
	if item.ID == ros.ViewActionJump {
		ip, id := w.SelectedNeighborIP()
		a.Modal.OpenJump(w, ip, id)
		return a, nil
	}
	if item.ID == ros.ViewActionClose {
		a.closeWindowAt(a.ActiveIdx)
		return a, nil
	}

	w.ActiveView = item.ID
	w.SelectedRow = 0
	w.ScrollY = 0
	w.LastErr = ""
	w.FilterInput.Blur()
	w.PingInput.Blur()
	w.TerminalInput.Blur()

	if item.ID == ros.ViewTerminal {
		w.Focus = FocusInput
		w.TerminalInput.Focus()
		return a, nil
	}
	if item.ID == ros.ViewPing {
		w.Focus = FocusInput
		w.PingInput.Focus()
		if w.RawOutput == "" {
			w.Loading = true
			return a, fetchViewCmd(w, ros.ViewPing, item.Command)
		}
		return a, nil
	}

	w.Loading = true
	return a, fetchViewCmd(w, item.ID, "")
}

func (a *App) runTerminalCommand(w *RouterWindow) (tea.Model, tea.Cmd) {
	cmdStr := strings.TrimSpace(w.TerminalInput.Value())
	if cmdStr == "" {
		return a, nil
	}
	w.TermHistory = append(w.TermHistory, cmdStr)
	w.TerminalInput.SetValue("")
	w.Loading = true
	return a, fetchViewCmd(w, ros.ViewTerminal, cmdStr)
}

func (a *App) submitModal(demo bool) (tea.Model, tea.Cmd) {
	if a.Modal.Connecting {
		return a, nil
	}
	cfg := a.Modal.Config(demo)
	if !demo && strings.TrimSpace(cfg.Host) == "" {
		a.Modal.ErrMsg = "Host / IP address is required."
		return a, nil
	}
	if demo && strings.TrimSpace(cfg.Host) == "" {
		if a.Modal.JumpParentID > 0 {
			cfg.Host = "10.10.0.2"
		} else {
			cfg.Host = "192.168.88.1"
		}
	}

	a.Modal.ErrMsg = ""
	a.Modal.Connecting = true

	if a.Modal.JumpParentID > 0 {
		parent := a.FindWindowByID(a.Modal.JumpParentID)
		if parent != nil {
			return a, dialJumpCmd(parent.Client, cfg, "")
		}
	}
	return a, dialDirectCmd(cfg, "")
}

func (a *App) saveManagerEntry() (tea.Model, tea.Cmd) {
	conn, err := a.Manager.BuildConnection()
	if err != nil {
		a.Manager.ErrMsg = err.Error()
		return a, nil
	}
	saved := a.Store.Upsert(conn)
	if err := a.Store.Save(); err != nil {
		a.Manager.ErrMsg = err.Error()
		return a, nil
	}
	a.Manager.Editing = false
	a.Manager.ErrMsg = ""
	a.StatusMsg = "Saved connection: " + saved.DisplayName()
	return a, nil
}

func (a *App) connectSelectedSaved(viaActive bool) (tea.Model, tea.Cmd) {
	list := a.Store.Filter(a.Manager.FilterInput.Value())
	if a.Manager.Selected < 0 || a.Manager.Selected >= len(list) {
		return a, nil
	}
	target := list[a.Manager.Selected]

	toCfg := func(c store.SavedConnection) ros.ConnectConfig {
		return ros.ConnectConfig{
			Host:     c.Host,
			Port:     c.PortOrDefault(),
			User:     c.UserOrDefault(),
			Password: c.Password,
			KeyPath:  c.KeyPath,
			Insecure: c.Insecure,
			Demo:     false,
		}
	}

	// If no saved password and no key, open Connect modal pre-filled so the user can type password
	needsPrompt := target.Password == "" && target.KeyPath == "" && target.ViaID == ""
	if needsPrompt && !viaActive {
		a.Manager.Open = false
		a.Modal.OpenDirect(target.Host)
		a.Modal.Fields[fieldPort].SetValue(target.PortOrDefault())
		a.Modal.Fields[fieldUser].SetValue(target.UserOrDefault())
		a.Modal.Insecure = target.Insecure
		a.Modal.SetFocus(fieldPass)
		return a, nil
	}

	if viaActive {
		parent := a.ActiveWindow()
		if parent == nil {
			a.Manager.ErrMsg = "No active window to jump through"
			return a, nil
		}
		if target.Password == "" && target.KeyPath == "" {
			a.Manager.Open = false
			a.Modal.OpenJump(parent, target.Host, target.DisplayName())
			a.Modal.Fields[fieldPort].SetValue(target.PortOrDefault())
			a.Modal.Fields[fieldUser].SetValue(target.UserOrDefault())
			a.Modal.Insecure = target.Insecure
			a.Modal.SetFocus(fieldPass)
			return a, nil
		}
		a.Manager.Open = false
		a.Modal.Open = true
		a.Modal.Connecting = true
		a.Modal.ErrMsg = ""
		return a, dialJumpCmd(parent.Client, toCfg(target), target.ID)
	}

	// Resolve saved Via chain (auto-jump!)
	chain, err := a.Store.ViaChain(target.ID)
	if err != nil {
		a.Manager.ErrMsg = err.Error()
		return a, nil
	}

	// Reuse an already-open parent SSH window if it matches a hop in the chain
	var existingParent ros.Client
	startIdx := 0
	for i := len(chain) - 2; i >= 0; i-- {
		for _, w := range a.Windows {
			if strings.EqualFold(w.Client.Host(), chain[i].Host) {
				existingParent = w.Client
				startIdx = i + 1
				break
			}
		}
		if existingParent != nil {
			break
		}
	}

	var cfgs []ros.ConnectConfig
	for i := startIdx; i < len(chain); i++ {
		cfgs = append(cfgs, toCfg(chain[i]))
	}

	a.Manager.Open = false
	a.Modal.Open = true
	a.Modal.Connecting = true
	a.Modal.ErrMsg = ""
	a.StatusMsg = "Connecting to " + target.DisplayName() + "..."
	return a, dialChainCmd(existingParent, cfgs, target.ID)
}

func (a *App) openAddForActive() (tea.Model, tea.Cmd) {
	w := a.ActiveWindow()
	if w == nil || a.Modal.Open || a.Manager.Open {
		return a, nil
	}
	item, ok := ros.FindMenuItem(w.ActiveView)
	if !ok || item.AddCommand == "" {
		a.StatusMsg = "Add is not supported in this view"
		return a, nil
	}
	a.Edit.OpenAdd(w.ID, w.ActiveView, item)
	return a, nil
}

func (a *App) openEditForActive() (tea.Model, tea.Cmd) {
	w := a.ActiveWindow()
	if w == nil || a.Modal.Open || a.Manager.Open {
		return a, nil
	}
	item, ok := ros.FindMenuItem(w.ActiveView)
	if !ok || item.SetCommand == "" {
		a.StatusMsg = "This view is read-only"
		return a, nil
	}
	if w.ActiveView == ros.ViewDashboard || w.ActiveView == ros.ViewResources {
		a.Edit.OpenIdentity(w.ID, w.ActiveView, w.Client.Identity())
		return a, nil
	}
	rows := w.FilteredRows()
	if w.SelectedRow < 0 || w.SelectedRow >= len(rows) {
		a.StatusMsg = "Select a row first to edit"
		return a, nil
	}
	a.Edit.OpenRow(w.ID, w.ActiveView, item, rows[w.SelectedRow])
	return a, nil
}

func (a *App) submitEdit(toggle bool) (tea.Model, tea.Cmd) {
	if !a.Edit.Open || a.Edit.Saving {
		return a, nil
	}
	w := a.FindWindowByID(a.Edit.WindowID)
	if w == nil {
		a.Edit.Open = false
		return a, nil
	}
	var cmdStr string
	var err error
	newIdentity := ""
	if toggle {
		cmdStr, err = a.Edit.BuildToggleCommand()
	} else {
		cmdStr, err = a.Edit.BuildCommand()
		if a.Edit.SetCommand == "/system identity set" && len(a.Edit.Inputs) > 0 {
			newIdentity = strings.TrimSpace(a.Edit.Inputs[0].Value())
		}
	}
	if err != nil {
		a.Edit.ErrMsg = err.Error()
		return a, nil
	}
	a.Edit.ErrMsg = ""
	a.Edit.Saving = true
	return a, applyEditCmd(w.Client, w.ID, a.Edit.View, cmdStr, newIdentity)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
