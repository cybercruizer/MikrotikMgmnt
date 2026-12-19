package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"mikrotik-tui/internal/ros"
)

func sidebarWidth() int {
	return 24
}

func (a *App) View() string {
	a.Zones.Reset()
	if a.Width < 40 {
		a.Width = 40
	}
	if a.Height < 14 {
		a.Height = 14
	}

	tabBar := a.renderTabBar(0)
	statusBar := a.renderStatusBar(a.Height - 1)

	bodyHeight := a.Height - 2
	if bodyHeight < 8 {
		bodyHeight = 8
	}

	var body string
	w := a.ActiveWindow()
	if a.Edit.Open {
		body = a.renderEditModal(1, bodyHeight)
	} else if a.Manager.Open {
		body = a.renderManagerScreen(1, bodyHeight)
	} else if w == nil || a.Modal.Open {
		if a.Modal.Open {
			body = a.renderModalScreen(1, bodyHeight)
		} else {
			body = a.renderWelcome(bodyHeight)
		}
	} else {
		sidebar := a.renderSidebar(w, 1, bodyHeight)
		contentW := a.Width - sidebarWidth()
		if contentW < 20 {
			contentW = 20
		}
		content := a.renderContent(w, sidebarWidth(), 1, contentW, bodyHeight)
		body = lipgloss.JoinHorizontal(lipgloss.Top, sidebar, content)
	}

	// Strictly clamp body to EXACTLY bodyHeight lines so the topbar (row 0)
	// and status bar (last row) are ALWAYS visible and never scrolled off-screen.
	body = fitExactHeight(body, bodyHeight)

	return lipgloss.JoinVertical(lipgloss.Left, tabBar, body, statusBar)
}

func fitExactHeight(s string, height int) string {
	if height <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (a *App) renderTabBar(y int) string {
	var parts []string
	x := 0

	brand := lipgloss.NewStyle().
		Background(lipgloss.Color("#0284C7")).
		Foreground(lipgloss.Color("#FFFFFF")).
		Bold(true).
		Padding(0, 1).
		Render("WinTUI")
	parts = append(parts, brand)
	x += lipgloss.Width(brand)

	for i, w := range a.Windows {
		title := w.TabTitle()
		closeStr := " ×"
		style := InactiveTabStyle
		if i == a.ActiveIdx {
			style = ActiveTabStyle
		}
		tabText := style.Render(title + closeStr)
		tw := lipgloss.Width(tabText)
		// Main tab hit zone (excluding last 2 chars for ×)
		a.Zones.Add(ZoneTab, x, y, x+tw-4, y, i, title)
		a.Zones.Add(ZoneTabClose, x+tw-3, y, x+tw-1, y, i, "close")
		parts = append(parts, tabText)
		x += tw
		sep := TabBarStyle.Render(" ")
		parts = append(parts, sep)
		x += 1
	}

	newBtn := NewTabBtnStyle.Render("+ Connect")
	nw := lipgloss.Width(newBtn)
	a.Zones.Add(ZoneNewConnect, x, y, x+nw-1, y, -1, "connect")
	parts = append(parts, newBtn)
	x += nw + 1
	parts = append(parts, TabBarStyle.Render(" "))

	savedBtn := lipgloss.NewStyle().
		Background(lipgloss.Color("#312E81")).
		Foreground(lipgloss.Color("#E0E7FF")).
		Bold(true).
		Padding(0, 1).
		Render(fmt.Sprintf("★ Saved (%d)", len(a.Store.Connections)))
	sw := lipgloss.Width(savedBtn)
	a.Zones.Add(ZoneOpenSaved, x, y, x+sw-1, y, -1, "saved")
	parts = append(parts, savedBtn)
	x += sw + 1
	parts = append(parts, TabBarStyle.Render(" "))

	if len(a.Windows) > 0 {
		jumpBtn := JumpBtnStyle.Render("⤳ SSH via this")
		jw := lipgloss.Width(jumpBtn)
		a.Zones.Add(ZoneNewJump, x, y, x+jw-1, y, -1, "jump")
		parts = append(parts, jumpBtn)
		x += jw
	}

	bar := strings.Join(parts, "")
	rem := a.Width - lipgloss.Width(bar)
	if rem > 0 {
		bar += TabBarStyle.Render(strings.Repeat(" ", rem))
	}
	return lipgloss.NewStyle().MaxWidth(a.Width).MaxHeight(1).Render(bar)
}

func (a *App) renderSidebar(w *RouterWindow, startY, height int) string {
	sw := sidebarWidth() - 1 // 1 col for right border
	var lines []string

	// Router badge at top of sidebar
	id := w.Client.Identity()
	if id == "" {
		id = w.Client.Host()
	}
	badge := lipgloss.NewStyle().
		Foreground(colorAccent).
		Bold(true).
		Padding(0, 1).
		Width(sw).
		Render(truncate(id, sw-2))
	sub := w.Client.Host()
	if w.Client.IsDemo() {
		sub += " [DEMO]"
	}
	subLine := lipgloss.NewStyle().
		Foreground(colorSubtle).
		Padding(0, 1).
		Width(sw).
		Render(truncate(sub, sw-2))
	lines = append(lines, badge, subLine)

	// Scrollable menu viewport so items are never trimmed off the bottom
	avail := height - 2
	if avail < 1 {
		avail = 1
	}

	// Keep active/focused MenuIdx in view
	if w.MenuIdx < w.MenuScrollY {
		w.MenuScrollY = w.MenuIdx
	}
	if w.MenuIdx >= w.MenuScrollY+avail {
		w.MenuScrollY = w.MenuIdx - avail + 1
	}
	// When opening near top, avoid hiding the very first item
	if w.MenuScrollY < 0 {
		w.MenuScrollY = 0
	}
	maxScroll := len(w.Menu) - avail
	if maxScroll < 0 {
		maxScroll = 0
	}
	if w.MenuScrollY > maxScroll {
		w.MenuScrollY = maxScroll
	}

	showUp := w.MenuScrollY > 0 && avail >= 3
	showDown := w.MenuScrollY+avail < len(w.Menu) && avail >= 3
	itemSlots := avail
	if showUp {
		itemSlots--
	}
	if showDown {
		itemSlots--
	}
	// Adjust scroll again if indicators reduced visible slots
	if w.MenuIdx >= w.MenuScrollY+itemSlots {
		w.MenuScrollY = w.MenuIdx - itemSlots + 1
		if w.MenuScrollY > len(w.Menu)-itemSlots {
			w.MenuScrollY = maxInt(0, len(w.Menu)-itemSlots)
		}
		showUp = w.MenuScrollY > 0 && avail >= 3
		showDown = w.MenuScrollY+itemSlots < len(w.Menu) && avail >= 3
	}

	curY := startY + 2
	if showUp {
		ind := lipgloss.NewStyle().Foreground(colorSubtle).Width(sw).Align(lipgloss.Center).Render("▲ scroll")
		lines = append(lines, ind)
		curY++
	}

	endIdx := minInt(len(w.Menu), w.MenuScrollY+itemSlots)
	for idx := w.MenuScrollY; idx < endIdx; idx++ {
		item := w.Menu[idx]
		if item.IsHeader {
			hdr := MenuSectionStyle.Width(sw).Render(item.Section)
			lines = append(lines, hdr)
			curY++
			continue
		}

		label := fmt.Sprintf("%s %s", item.Icon, item.Label)
		style := MenuItemStyle
		if item.IsAction {
			style = MenuActionStyle
		}
		if item.ID == w.ActiveView && !item.IsAction {
			style = MenuItemActiveStyle
		} else if idx == w.MenuIdx && w.Focus == FocusSidebar {
			style = MenuItemFocusedStyle
		}

		rendered := style.Width(sw).Render(truncate(label, sw-2))
		a.Zones.Add(ZoneMenuItem, 0, curY, sw-1, curY, idx, item.Label)
		lines = append(lines, rendered)
		curY++
	}

	if showDown {
		ind := lipgloss.NewStyle().Foreground(colorSubtle).Width(sw).Align(lipgloss.Center).Render("▼ more")
		lines = append(lines, ind)
		curY++
	}

	for len(lines) < height {
		lines = append(lines, lipgloss.NewStyle().Width(sw).Background(colorPanel).Render(""))
	}

	sideStyle := SidebarStyle
	if w.Focus == FocusSidebar {
		sideStyle = sideStyle.BorderForeground(colorAccent)
	}
	return sideStyle.Width(sw).Height(height).Render(strings.Join(lines[:height], "\n"))
}

func (a *App) renderContent(w *RouterWindow, startX, startY, width, height int) string {
	var lines []string
	curY := startY

	// Header row with breadcrumb + Refresh + context actions
	item, _ := ros.FindMenuItem(w.ActiveView)
	title := fmt.Sprintf(" %s > %s", w.Client.Identity(), item.Label)
	if w.ParentName != "" {
		title += fmt.Sprintf("  (via %s)", w.ParentName)
	}
	if w.Loading {
		title += "  ⏳ loading..."
	}

	refreshBtn := BtnPrimaryStyle.Render("↻ Refresh")
	rw := lipgloss.Width(refreshBtn)

	addBtn := ""
	aw := 0
	if item.AddCommand != "" {
		addBtn = " " + NewTabBtnStyle.Render("+ Add (a)")
		aw = lipgloss.Width(addBtn)
	}

	editBtn := ""
	ew := 0
	if item.SetCommand != "" {
		lbl := "✎ Edit (e)"
		if w.ActiveView == ros.ViewDashboard || w.ActiveView == ros.ViewResources {
			lbl = "✎ Identity (e)"
		}
		editBtn = " " + lipgloss.NewStyle().
			Background(lipgloss.Color("#1E3A5F")).
			Foreground(colorAccent).
			Bold(true).
			Padding(0, 1).
			Render(lbl)
		ew = lipgloss.Width(editBtn)
	}

	jumpBtn := ""
	jw := 0
	if w.ActiveView == ros.ViewNeighbors {
		jumpBtn = " " + JumpBtnStyle.Render("⤳ SSH Selected")
		jw = lipgloss.Width(jumpBtn)
	}

	titleSpace := width - rw - aw - ew - jw - 2
	if titleSpace < 10 {
		titleSpace = 10
	}
	hdrLeft := HeaderTitleStyle.Width(titleSpace).Render(truncate(title, titleSpace))
	hdrLine := hdrLeft + refreshBtn + addBtn + editBtn + jumpBtn
	rx := startX + titleSpace
	a.Zones.Add(ZoneRefresh, rx, curY, rx+rw-1, curY, 0, "refresh")
	curBtnX := rx + rw
	if aw > 0 {
		a.Zones.Add(ZoneAddOpen, curBtnX+1, curY, curBtnX+aw-1, curY, 0, "add")
		curBtnX += aw
	}
	if ew > 0 {
		a.Zones.Add(ZoneEditOpen, curBtnX+1, curY, curBtnX+ew-1, curY, 0, "edit")
		curBtnX += ew
	}
	if jw > 0 {
		a.Zones.Add(ZoneJumpSelected, curBtnX+1, curY, curBtnX+jw-1, curY, 0, "jump_selected")
	}
	lines = append(lines, hdrLine)
	curY++

	// Divider
	lines = append(lines, lipgloss.NewStyle().Foreground(colorBorder).Render(strings.Repeat("─", width)))
	curY++

	// Error banner if any
	if w.LastErr != "" {
		errLine := BadgeRed.Render(" Error: " + truncate(w.LastErr, width-10))
		lines = append(lines, errLine)
		curY++
	}

	remainingH := height - (curY - startY)
	if remainingH < 4 {
		remainingH = 4
	}

	switch w.ActiveView {
	case ros.ViewDashboard:
		lines = append(lines, a.renderDashboard(w, width, remainingH)...)
	case ros.ViewResources:
		lines = append(lines, a.renderKeyValues(w, width, remainingH)...)
	case ros.ViewPing:
		lines = append(lines, a.renderPing(w, startX, curY, width, remainingH)...)
	case ros.ViewTerminal:
		lines = append(lines, a.renderTerminal(w, startX, curY, width, remainingH)...)
	default:
		lines = append(lines, a.renderTableView(w, startX, curY, width, remainingH)...)
	}

	// Enforce exact line height and prevent horizontal overflow into sidebar/edges
	if len(lines) > height {
		lines = lines[:height]
	}
	for i := range lines {
		lines[i] = lipgloss.NewStyle().MaxWidth(width).Render(lines[i])
	}
	for len(lines) < height {
		lines = append(lines, "")
	}

	return lipgloss.NewStyle().Width(width).Height(height).MaxWidth(width).Render(strings.Join(lines, "\n"))
}

func (a *App) renderDashboard(w *RouterWindow, width, height int) []string {
	kv := make(map[string]string)
	for _, p := range w.KVData {
		kv[p[0]] = p[1]
	}
	val := func(k string) string {
		if v := kv[k]; v != "" {
			return v
		}
		return "—"
	}

	// Each CardStyle uses RoundedBorder() (+2 cols total width).
	// For 3 cards + 2 single-space gaps + 2 margin cols:
	// 3*(cardW + 2) + 4 <= width  =>  cardW = (width - 10) / 3
	innerW := width - 2
	if innerW < 30 {
		innerW = 30
	}
	cardW := (innerW - 8) / 3
	if cardW < 10 {
		cardW = 10
	}

	card := func(title, big, sub string) string {
		textW := cardW - 2 // Padding(0, 1)
		if textW < 6 {
			textW = 6
		}
		body := lipgloss.NewStyle().Foreground(colorMuted).Render(truncate(title, textW)) + "\n" +
			lipgloss.NewStyle().Foreground(colorAccent).Bold(true).Render(truncate(big, textW)) + "\n" +
			lipgloss.NewStyle().Foreground(colorSubtle).Render(truncate(sub, textW))
		return CardStyle.Width(cardW).Render(body)
	}

	row1 := lipgloss.JoinHorizontal(lipgloss.Top,
		" ",
		card("IDENTITY", w.Client.Identity(), w.Client.Host()+":"+w.Client.Port()),
		" ",
		card("BOARD / ROUTEROS", val("board-name"), "v"+val("version")),
		" ",
		card("UPTIME", val("uptime"), val("architecture-name")),
	)

	row2 := lipgloss.JoinHorizontal(lipgloss.Top,
		" ",
		card("CPU LOAD", val("cpu-load"), val("cpu-count")+" cores @ "+val("cpu-frequency")),
		" ",
		card("MEMORY FREE", val("free-memory"), "of "+val("total-memory")),
		" ",
		card("STORAGE FREE", val("free-hdd-space"), "of "+val("total-hdd-space")),
	)

	hopBoxW := 3*(cardW+2) + 2 - 2 // match exact outer width of 3-card row minus 2 border cols
	if hopBoxW < 20 {
		hopBoxW = 20
	}
	hopTextW := hopBoxW - 2
	hops := "Hop Chain: " + strings.Join(w.Client.HopChain(), " → ")
	hopCard := lipgloss.JoinHorizontal(lipgloss.Top,
		" ",
		CardStyle.Width(hopBoxW).Render(
			BadgeGreen.Render("● CONNECTED")+"  "+lipgloss.NewStyle().Foreground(colorText).Render(truncate(hops, hopTextW-14))+"\n"+
				BadgeMuted.Render(truncate("Tip: Open Neighbors & double-click any router to SSH into it in a new window.", hopTextW)),
		),
	)

	block := lipgloss.JoinVertical(lipgloss.Left, "", row1, "", row2, "", hopCard)
	return strings.Split(block, "\n")
}

func (a *App) renderKeyValues(w *RouterWindow, width, height int) []string {
	var lines []string
	if len(w.KVData) == 0 {
		lines = append(lines, BadgeMuted.Render("  No resource data loaded yet. Press [r] or click Refresh."))
		return lines
	}
	for _, p := range w.KVData {
		k := lipgloss.NewStyle().Foreground(colorAccent).Width(24).Render("  " + p[0])
		v := lipgloss.NewStyle().Foreground(colorText).Render(p[1])
		lines = append(lines, k+" : "+v)
	}
	return lines
}

func (a *App) renderPing(w *RouterWindow, startX, startY, width, height int) []string {
	var lines []string
	prompt := lipgloss.NewStyle().Foreground(colorMuted).Render(" Target: ")
	inputStr := w.PingInput.View()
	runBtn := BtnPrimaryStyle.Render("▶ Run Ping")
	row := prompt + inputStr + "  " + runBtn

	btnX := startX + lipgloss.Width(prompt) + lipgloss.Width(inputStr) + 2
	a.Zones.Add(ZonePingRun, btnX, startY, btnX+lipgloss.Width(runBtn)-1, startY, 0, "ping_run")

	lines = append(lines, row)
	lines = append(lines, lipgloss.NewStyle().Foreground(colorBorder).Render(strings.Repeat("─", width)))

	if strings.TrimSpace(w.RawOutput) == "" {
		lines = append(lines, BadgeMuted.Render("  Enter an IP or hostname and click Run Ping (or press Enter)."))
	} else {
		for _, l := range strings.Split(strings.TrimRight(w.RawOutput, "\n"), "\n") {
			lines = append(lines, " "+truncate(l, width-2))
		}
	}
	return lines
}

func (a *App) renderTerminal(w *RouterWindow, startX, startY, width, height int) []string {
	var lines []string
	logHeight := height - 3
	if logHeight < 3 {
		logHeight = 3
	}

	start := 0
	if len(w.TermLog) > logHeight {
		start = len(w.TermLog) - logHeight
		if w.ScrollY < start {
			start = maxInt(0, w.ScrollY)
		}
	}
	end := minInt(len(w.TermLog), start+logHeight)
	for i := start; i < end; i++ {
		lines = append(lines, " "+truncate(w.TermLog[i], width-2))
	}
	for len(lines) < logHeight {
		lines = append(lines, "")
	}

	lines = append(lines, lipgloss.NewStyle().Foreground(colorBorder).Render(strings.Repeat("─", width)))
	prompt := lipgloss.NewStyle().Foreground(colorGreen).Bold(true).Render(fmt.Sprintf(" [%s@%s] > ", w.Client.User(), w.Client.Identity()))
	inputW := width - lipgloss.Width(prompt) - 12
	if inputW < 15 {
		inputW = 15
	}
	w.TerminalInput.Width = inputW
	runBtn := BtnPrimaryStyle.Render("↵ Run")
	btnY := startY + logHeight + 1
	btnX := startX + lipgloss.Width(prompt) + lipgloss.Width(w.TerminalInput.View()) + 1
	a.Zones.Add(ZoneTerminalRun, btnX, btnY, btnX+lipgloss.Width(runBtn)-1, btnY, 0, "term_run")

	lines = append(lines, prompt+w.TerminalInput.View()+" "+runBtn)
	return lines
}

func (a *App) renderTableView(w *RouterWindow, startX, startY, width, height int) []string {
	var lines []string
	curY := startY

	// Filter bar
	filterLbl := lipgloss.NewStyle().Foreground(colorMuted).Render(" Filter (/): ")
	hint := ""
	if w.ActiveView == ros.ViewNeighbors {
		hint = BadgeAmber.Render("   [Double-click or Enter → SSH via this router]")
	} else if item, ok := ros.FindMenuItem(w.ActiveView); ok && item.SetCommand != "" {
		hint = BadgeMuted.Render("   [Double-click or 'e' → Edit value]")
	}
	lines = append(lines, filterLbl+w.FilterInput.View()+hint)
	curY++

	rows := w.FilteredRows()
	cols := w.Table.Columns

	if len(cols) == 0 || len(rows) == 0 {
		if strings.TrimSpace(w.RawOutput) != "" && len(cols) == 0 {
			for _, l := range strings.Split(strings.TrimRight(w.RawOutput, "\n"), "\n") {
				lines = append(lines, " "+truncate(l, width-2))
			}
		} else {
			lines = append(lines, BadgeMuted.Render("  No matching rows."))
		}
		return lines
	}

	// Calculate column widths
	colWidths := make([]int, len(cols))
	total := 0
	for ci, col := range cols {
		cw := len(col)
		for _, r := range rows {
			if len(r[col]) > cw {
				cw = len(r[col])
			}
		}
		if cw > 28 {
			cw = 28
		}
		colWidths[ci] = cw
		total += cw + 2
	}
	// Shrink last column(s) softly if wider than viewport
	if total > width-2 && len(colWidths) > 0 {
		over := total - (width - 2)
		last := len(colWidths) - 1
		if colWidths[last]-over >= 10 {
			colWidths[last] -= over
		}
	}

	// Header row
	var hdrParts []string
	for ci, col := range cols {
		hdrParts = append(hdrParts, padRight(strings.ToUpper(col), colWidths[ci]))
	}
	lines = append(lines, TableHeaderStyle.Width(width).Render(" "+strings.Join(hdrParts, "  ")))
	curY++

	// Visible rows window
	maxRows := height - 2
	if maxRows < 1 {
		maxRows = 1
	}
	if w.SelectedRow >= w.ScrollY+maxRows {
		w.ScrollY = w.SelectedRow - maxRows + 1
	}
	if w.SelectedRow < w.ScrollY {
		w.ScrollY = w.SelectedRow
	}
	if w.ScrollY < 0 {
		w.ScrollY = 0
	}

	endRow := minInt(len(rows), w.ScrollY+maxRows)
	for ri := w.ScrollY; ri < endRow; ri++ {
		r := rows[ri]
		var cells []string
		for ci, col := range cols {
			cells = append(cells, padRight(r[col], colWidths[ci]))
		}
		lineText := " " + strings.Join(cells, "  ")
		rowStyle := TableRowStyle
		if ri == w.SelectedRow {
			rowStyle = TableRowSelectedStyle
		} else if ri%2 == 1 {
			rowStyle = TableRowAltStyle
		}
		lines = append(lines, rowStyle.Width(width).Render(truncate(lineText, width)))
		a.Zones.Add(ZoneTableRow, startX, curY, startX+width-1, curY, ri, "row")
		curY++
	}

	return lines
}

func (a *App) renderWelcome(height int) string {
	msg := lipgloss.NewStyle().
		Foreground(colorMuted).
		Width(a.Width).
		Height(height).
		Align(lipgloss.Center, lipgloss.Center).
		Render("No active MikroTik windows. Click '+ Connect' above.")
	return msg
}

func (a *App) renderModalScreen(startY, height int) string {
	title := "Connect to MikroTik (SSH)"
	subtitle := "Direct SSH connection into a new window"
	if a.Modal.JumpParentID > 0 {
		title = "⤳ Jump SSH via Current MikroTik"
		subtitle = "Tunnel through: " + a.Modal.JumpParentLbl + " (opens new window)"
	}

	fieldLabels := []string{"Host / IP", "Port", "Username", "Password", "Key Path"}
	boxW := 56
	var lines []string

	lines = append(lines, lipgloss.NewStyle().Foreground(colorAccent).Bold(true).Render(title))
	lines = append(lines, lipgloss.NewStyle().Foreground(colorMuted).Render(subtitle))
	lines = append(lines, "")

	for i, lbl := range fieldLabels {
		marker := "  "
		if i == a.Modal.ActiveField {
			marker = "▸ "
		}
		line := fmt.Sprintf("%s%-10s %s", marker, lbl+":", a.Modal.Fields[i].View())
		lines = append(lines, line)
	}

	chk := "[ ]"
	if a.Modal.Insecure {
		chk = "[✓]"
	}
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("  %s Ignore SSH Host Key (lab / field mode)", chk))

	if a.Modal.Connecting {
		lines = append(lines, "")
		lines = append(lines, BadgeAmber.Render("  ⏳ Establishing SSH connection..."))
	} else if a.Modal.ErrMsg != "" {
		lines = append(lines, "")
		lines = append(lines, BadgeRed.Render("  "+truncate(a.Modal.ErrMsg, boxW-6)))
	}

	lines = append(lines, "")
	connectBtn := BtnPrimaryStyle.Render("Connect (Enter)")
	demoBtn := JumpBtnStyle.Render("Demo (Ctrl+D)")
	saveBtn := lipgloss.NewStyle().
		Background(lipgloss.Color("#312E81")).
		Foreground(lipgloss.Color("#E0E7FF")).
		Bold(true).
		Padding(0, 1).
		Render("★ Save")
	cancelBtn := BtnStyle.Render("Cancel (Esc)")
	btnRow := connectBtn + "  " + demoBtn + "  " + saveBtn
	if len(a.Windows) > 0 {
		btnRow += "  " + cancelBtn
	}
	lines = append(lines, btnRow)

	boxW = 64
	modal := ModalBoxStyle.Width(boxW).Render(strings.Join(lines, "\n"))
	modalW := lipgloss.Width(modal)
	modalH := lipgloss.Height(modal)
	topPad := (height - modalH) / 2
	if topPad < 0 {
		topPad = 0
	}
	leftPad := (a.Width - modalW) / 2
	if leftPad < 0 {
		leftPad = 0
	}

	// Register exact modal click zones matching ModalBoxStyle (border 1 + padding top 1, left 2)
	contentX := leftPad + 3
	contentY := startY + topPad + 2
	for i := range fieldLabels {
		fy := contentY + 3 + i
		a.Zones.Add(ZoneModalField, contentX, fy, contentX+boxW-8, fy, i, fieldLabels[i])
	}
	chkY := contentY + 3 + len(fieldLabels) + 1
	a.Zones.Add(ZoneModalToggleInsecure, contentX, chkY, contentX+42, chkY, 0, "insecure")

	btnY := chkY + 2
	if a.Modal.Connecting || a.Modal.ErrMsg != "" {
		btnY += 2
	}
	bx := contentX
	a.Zones.Add(ZoneModalSubmit, bx, btnY, bx+lipgloss.Width(connectBtn)-1, btnY, 0, "connect")
	bx += lipgloss.Width(connectBtn) + 2
	a.Zones.Add(ZoneModalDemo, bx, btnY, bx+lipgloss.Width(demoBtn)-1, btnY, 0, "demo")
	bx += lipgloss.Width(demoBtn) + 2
	a.Zones.Add(ZoneModalSaveProfile, bx, btnY, bx+lipgloss.Width(saveBtn)-1, btnY, 0, "save_profile")
	if len(a.Windows) > 0 {
		bx += lipgloss.Width(saveBtn) + 2
		a.Zones.Add(ZoneModalCancel, bx, btnY, bx+lipgloss.Width(cancelBtn)-1, btnY, 0, "cancel")
	}

	return lipgloss.NewStyle().
		Width(a.Width).
		Height(height).
		MaxHeight(height).
		Align(lipgloss.Center, lipgloss.Center).
		Render(modal)
}

func (a *App) renderManagerScreen(startY, height int) string {
	if a.Manager.Editing {
		return a.renderManagerEditor(startY, height)
	}

	boxW := minInt(a.Width-4, 98)
	if boxW < 56 {
		boxW = 56
	}
	innerW := boxW - 6

	var lines []string
	title := lipgloss.NewStyle().Foreground(colorAccent).Bold(true).Render("★ Saved Connections (Connection Manager)")
	pathInfo := lipgloss.NewStyle().Foreground(colorSubtle).Render(truncate(a.Store.Path, innerW))
	lines = append(lines, title)
	lines = append(lines, pathInfo)
	lines = append(lines, "")

	// Toolbar row
	btnAdd := NewTabBtnStyle.Render("+ Add (a)")
	btnEdit := BtnStyle.Render("✎ Edit (e)")
	btnConn := BtnPrimaryStyle.Render("Connect (Enter)")
	btnJump := JumpBtnStyle.Render("⤳ Jump via Active (J)")
	btnDel := BtnDangerStyle.Render("✕ Del (d)")
	btnClose := BtnStyle.Render("Close (Esc)")
	toolbar := strings.Join([]string{btnAdd, btnEdit, btnConn, btnJump, btnDel, btnClose}, " ")
	lines = append(lines, toolbar)
	lines = append(lines, lipgloss.NewStyle().Foreground(colorMuted).Render("Filter (/): ")+a.Manager.FilterInput.View())
	lines = append(lines, "")

	list := a.Store.Filter(a.Manager.FilterInput.Value())
	maxRows := minInt(12, maxInt(4, height-14))
	hdr := fmt.Sprintf(" %-18s  %-19s  %-10s  %-10s  %-14s  %s", "NAME", "HOST:PORT", "USER", "GROUP", "VIA (JUMP)", "LAST SEEN")
	lines = append(lines, TableHeaderStyle.Width(innerW).Render(truncate(hdr, innerW)))

	if len(list) == 0 {
		lines = append(lines, BadgeMuted.Render("  No saved connections yet. Click [+ Add] or use [★ Save] from Connect."))
	} else {
		if a.Manager.Selected >= len(list) {
			a.Manager.Selected = len(list) - 1
		}
		if a.Manager.Selected < a.Manager.ScrollY {
			a.Manager.Selected = maxInt(0, a.Manager.Selected)
			a.Manager.ScrollY = a.Manager.Selected
		}
		if a.Manager.Selected >= a.Manager.ScrollY+maxRows {
			a.Manager.ScrollY = a.Manager.Selected - maxRows + 1
		}
		end := minInt(len(list), a.Manager.ScrollY+maxRows)
		for i := a.Manager.ScrollY; i < end; i++ {
			c := list[i]
			via := "Direct"
			if c.ViaID != "" {
				if p, ok := a.Store.FindByID(c.ViaID); ok {
					via = "⤳ " + p.DisplayName()
				}
			}
			hostPort := fmt.Sprintf("%s:%s", c.Host, c.PortOrDefault())
			row := fmt.Sprintf(" %-18s  %-19s  %-10s  %-10s  %-14s  %s",
				truncate(c.DisplayName(), 18),
				truncate(hostPort, 19),
				truncate(c.UserOrDefault(), 10),
				truncate(c.Group, 10),
				truncate(via, 14),
				c.LastConnected,
			)
			st := TableRowStyle
			if i == a.Manager.Selected {
				st = TableRowSelectedStyle
			} else if i%2 == 1 {
				st = TableRowAltStyle
			}
			lines = append(lines, st.Width(innerW).Render(truncate(row, innerW)))
		}
	}

	if a.Manager.ErrMsg != "" {
		lines = append(lines, "")
		lines = append(lines, BadgeRed.Render(" "+truncate(a.Manager.ErrMsg, innerW-2)))
	}
	lines = append(lines, "")
	lines = append(lines, BadgeMuted.Render("Tip: Double-click a row to connect (auto-jumps if Via is configured)."))

	modal := ModalBoxStyle.Width(boxW).Render(strings.Join(lines, "\n"))
	modalW := lipgloss.Width(modal)
	modalH := lipgloss.Height(modal)
	topPad := maxInt(0, (height-modalH)/2)
	leftPad := maxInt(0, (a.Width-modalW)/2)
	contentX := leftPad + 3
	contentY := startY + topPad + 2

	// Register toolbar zones
	ty := contentY + 3
	tx := contentX
	addZone := func(kind ZoneKind, rendered, lbl string) {
		w := lipgloss.Width(rendered)
		a.Zones.Add(kind, tx, ty, tx+w-1, ty, 0, lbl)
		tx += w + 1
	}
	addZone(ZoneMgrAdd, btnAdd, "add")
	addZone(ZoneMgrEdit, btnEdit, "edit")
	addZone(ZoneMgrConnect, btnConn, "connect")
	addZone(ZoneMgrJump, btnJump, "jump")
	addZone(ZoneMgrDelete, btnDel, "del")
	addZone(ZoneMgrClose, btnClose, "close")

	// Register list row zones
	rowStartY := contentY + 7
	if len(list) > 0 {
		end := minInt(len(list), a.Manager.ScrollY+maxRows)
		for i := a.Manager.ScrollY; i < end; i++ {
			ry := rowStartY + (i - a.Manager.ScrollY)
			a.Zones.Add(ZoneMgrRow, contentX, ry, contentX+innerW-1, ry, i, list[i].DisplayName())
		}
	}

	return lipgloss.NewStyle().
		Width(a.Width).
		Height(height).
		MaxHeight(height).
		Align(lipgloss.Center, lipgloss.Center).
		Render(modal)
}

func (a *App) renderManagerEditor(startY, height int) string {
	title := "★ Add Saved Connection"
	if a.Manager.EditID != "" {
		title = "✎ Edit Saved Connection"
	}
	labels := []string{"Name", "Host / IP", "Port", "Username", "Password", "Key Path", "Group", "Notes"}
	boxW := 62
	var lines []string

	lines = append(lines, lipgloss.NewStyle().Foreground(colorAccent).Bold(true).Render(title))
	lines = append(lines, "")

	for i, lbl := range labels {
		marker := "  "
		if i == a.Manager.ActiveField {
			marker = "▸ "
		}
		lines = append(lines, fmt.Sprintf("%s%-10s %s", marker, lbl+":", a.Manager.Fields[i].View()))
	}

	lines = append(lines, "")
	viaLine := fmt.Sprintf("  Jump Via:  [%s]  (click or Ctrl+J)", a.Manager.ViaLabel(a.Store))
	lines = append(lines, lipgloss.NewStyle().Foreground(colorAmber).Render(viaLine))

	savePwChk := "[ ]"
	if a.Manager.SavePassword {
		savePwChk = "[✓]"
	}
	lines = append(lines, fmt.Sprintf("  %s Save password in connections.json (plain text, 0600)", savePwChk))

	insChk := "[ ]"
	if a.Manager.Insecure {
		insChk = "[✓]"
	}
	lines = append(lines, fmt.Sprintf("  %s Ignore SSH Host Key (lab / field mode)", insChk))

	if a.Manager.ErrMsg != "" {
		lines = append(lines, "")
		lines = append(lines, BadgeRed.Render("  "+truncate(a.Manager.ErrMsg, boxW-6)))
	}

	lines = append(lines, "")
	btnSave := BtnPrimaryStyle.Render("Save (Enter / Ctrl+S)")
	btnCancel := BtnStyle.Render("Cancel (Esc)")
	lines = append(lines, btnSave+"  "+btnCancel)

	modal := ModalBoxStyle.Width(boxW).Render(strings.Join(lines, "\n"))
	modalW := lipgloss.Width(modal)
	modalH := lipgloss.Height(modal)
	topPad := maxInt(0, (height-modalH)/2)
	leftPad := maxInt(0, (a.Width-modalW)/2)
	contentX := leftPad + 3
	contentY := startY + topPad + 2

	for i := range labels {
		fy := contentY + 2 + i
		a.Zones.Add(ZoneMgrField, contentX, fy, contentX+boxW-8, fy, i, labels[i])
	}
	viaY := contentY + 2 + len(labels) + 1
	a.Zones.Add(ZoneMgrToggleVia, contentX, viaY, contentX+boxW-8, viaY, 0, "via")
	savePwY := viaY + 1
	a.Zones.Add(ZoneMgrToggleSavePw, contentX, savePwY, contentX+boxW-8, savePwY, 0, "save_pw")
	insY := savePwY + 1
	a.Zones.Add(ZoneMgrToggleInsecure, contentX, insY, contentX+boxW-8, insY, 0, "insecure")

	btnY := insY + 2
	if a.Manager.ErrMsg != "" {
		btnY += 2
	}
	bx := contentX
	a.Zones.Add(ZoneMgrSave, bx, btnY, bx+lipgloss.Width(btnSave)-1, btnY, 0, "save")
	bx += lipgloss.Width(btnSave) + 2
	a.Zones.Add(ZoneMgrCancel, bx, btnY, bx+lipgloss.Width(btnCancel)-1, btnY, 0, "cancel")

	return lipgloss.NewStyle().
		Width(a.Width).
		Height(height).
		MaxHeight(height).
		Align(lipgloss.Center, lipgloss.Center).
		Render(modal)
}

func (a *App) renderEditModal(startY, height int) string {
	boxW := 66
	var lines []string
	lines = append(lines, lipgloss.NewStyle().Foreground(colorAccent).Bold(true).Render(a.Edit.Title))
	targetInfo := a.Edit.SetCommand
	if a.Edit.RowIdx != "" {
		targetInfo += " " + a.Edit.RowIdx
	}
	lines = append(lines, lipgloss.NewStyle().Foreground(colorSubtle).Render(targetInfo))
	lines = append(lines, "")

	maxFields := minInt(12, maxInt(4, height-11))
	if a.Edit.ActiveField < a.Edit.ScrollY {
		a.Edit.ScrollY = a.Edit.ActiveField
	}
	if a.Edit.ActiveField >= a.Edit.ScrollY+maxFields {
		a.Edit.ScrollY = a.Edit.ActiveField - maxFields + 1
	}
	end := minInt(len(a.Edit.Keys), a.Edit.ScrollY+maxFields)
	for i := a.Edit.ScrollY; i < end; i++ {
		marker := "  "
		if i == a.Edit.ActiveField {
			marker = "▸ "
		}
		changed := ""
		if a.Edit.Inputs[i].Value() != a.Edit.Original[i] {
			changed = BadgeAmber.Render(" *")
		}
		lbl := truncate(a.Edit.Keys[i], 16)
		line := fmt.Sprintf("%s%-16s %s%s", marker, lbl+":", a.Edit.Inputs[i].View(), changed)
		lines = append(lines, line)
	}

	if a.Edit.Saving {
		lines = append(lines, "")
		lines = append(lines, BadgeAmber.Render("  ⏳ Applying change over SSH..."))
	} else if a.Edit.ErrMsg != "" {
		lines = append(lines, "")
		lines = append(lines, BadgeRed.Render("  "+truncate(a.Edit.ErrMsg, boxW-6)))
	}

	lines = append(lines, "")
	applyLbl := "Apply (Enter)"
	if a.Edit.IsAdd {
		applyLbl = "Add (Enter)"
	}
	btnApply := BtnPrimaryStyle.Render(applyLbl)
	btnToggle := ""
	if a.Edit.SupportsTog {
		if a.Edit.IsDisabled {
			btnToggle = NewTabBtnStyle.Render("Enable (Ctrl+X)")
		} else {
			btnToggle = JumpBtnStyle.Render("Disable (Ctrl+X)")
		}
	}
	btnCancel := BtnStyle.Render("Cancel (Esc)")
	btnRow := btnApply
	if btnToggle != "" {
		btnRow += "  " + btnToggle
	}
	btnRow += "  " + btnCancel
	lines = append(lines, btnRow)

	modal := ModalBoxStyle.Width(boxW).Render(strings.Join(lines, "\n"))
	modalW := lipgloss.Width(modal)
	modalH := lipgloss.Height(modal)
	topPad := maxInt(0, (height-modalH)/2)
	leftPad := maxInt(0, (a.Width-modalW)/2)
	contentX := leftPad + 3
	contentY := startY + topPad + 2

	for i := a.Edit.ScrollY; i < end; i++ {
		fy := contentY + 3 + (i - a.Edit.ScrollY)
		a.Zones.Add(ZoneEditField, contentX, fy, contentX+boxW-8, fy, i, a.Edit.Keys[i])
	}

	btnY := contentY + 3 + (end - a.Edit.ScrollY) + 1
	if a.Edit.Saving || a.Edit.ErrMsg != "" {
		btnY += 2
	}
	bx := contentX
	a.Zones.Add(ZoneEditApply, bx, btnY, bx+lipgloss.Width(btnApply)-1, btnY, 0, "apply")
	bx += lipgloss.Width(btnApply) + 2
	if btnToggle != "" {
		a.Zones.Add(ZoneEditToggle, bx, btnY, bx+lipgloss.Width(btnToggle)-1, btnY, 0, "toggle")
		bx += lipgloss.Width(btnToggle) + 2
	}
	a.Zones.Add(ZoneEditCancel, bx, btnY, bx+lipgloss.Width(btnCancel)-1, btnY, 0, "cancel")

	return lipgloss.NewStyle().
		Width(a.Width).
		Height(height).
		MaxHeight(height).
		Align(lipgloss.Center, lipgloss.Center).
		Render(modal)
}

func (a *App) renderStatusBar(y int) string {
	left := a.StatusMsg
	if w := a.ActiveWindow(); w != nil {
		focusLbl := "MENU"
		if w.Focus == FocusContent {
			focusLbl = "UI"
		} else if w.Focus == FocusInput {
			focusLbl = "INPUT"
		}
		chain := strings.Join(w.Client.HopChain(), " → ")
		refresh := ""
		if !w.LastRefresh.IsZero() {
			refresh = " | " + w.LastRefresh.Format("15:04:05")
		}
		left = fmt.Sprintf(" [%s] %s%s", focusLbl, chain, refresh)
		if a.StatusMsg != "" {
			left += "  • " + a.StatusMsg
		}
	}

	right := " a:Add e:Edit s:Saved F2:Menu F3:UI [Q Quit] "
	rightW := lipgloss.Width(right)
	qx := a.Width - 9
	a.Zones.Add(ZoneStatusQuit, qx, y, a.Width-1, y, 0, "quit")

	// StatusBarStyle has Padding(0, 1) => 2 horizontal padding chars.
	// Keep total rendered width STRICTLY <= a.Width so it NEVER wraps onto 2 lines!
	innerW := a.Width - 2
	if innerW < 10 {
		innerW = 10
	}
	avail := innerW - rightW
	if avail < 0 {
		avail = 0
		right = truncate(right, innerW)
	}
	line := padRight(left, avail) + right
	return StatusBarStyle.MaxWidth(a.Width).MaxHeight(1).Render(truncate(line, innerW))
}

func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

func padRight(s string, width int) string {
	s = truncate(s, width)
	w := lipgloss.Width(s)
	if w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}
