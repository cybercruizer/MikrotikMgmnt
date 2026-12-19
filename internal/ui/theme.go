package ui

import "github.com/charmbracelet/lipgloss"

var (
	colorBg         = lipgloss.Color("#0F172A") // deep slate
	colorPanel      = lipgloss.Color("#1E293B") // card/sidebar bg
	colorBorder     = lipgloss.Color("#334155") // subtle border
	colorAccent     = lipgloss.Color("#38BDF8") // sky blue (WinBox-ish highlight)
	colorAccentDark = lipgloss.Color("#0284C7")
	colorGreen      = lipgloss.Color("#22C55E")
	colorAmber      = lipgloss.Color("#F59E0B")
	colorRed        = lipgloss.Color("#EF4444")
	colorText       = lipgloss.Color("#F1F5F9")
	colorMuted      = lipgloss.Color("#94A3B8")
	colorSubtle     = lipgloss.Color("#64748B")
	colorSelectBg   = lipgloss.Color("#1E3A5F")

	TabBarStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#0B1120")).
			Foreground(colorText)

	ActiveTabStyle = lipgloss.NewStyle().
			Background(colorAccentDark).
			Foreground(lipgloss.Color("#FFFFFF")).
			Bold(true).
			Padding(0, 1)

	InactiveTabStyle = lipgloss.NewStyle().
				Background(colorPanel).
				Foreground(colorMuted).
				Padding(0, 1)

	NewTabBtnStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#14532D")).
			Foreground(lipgloss.Color("#DCFCE7")).
			Bold(true).
			Padding(0, 1)

	JumpBtnStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#78350F")).
			Foreground(lipgloss.Color("#FEF3C7")).
			Bold(true).
			Padding(0, 1)

	SidebarStyle = lipgloss.NewStyle().
			Background(colorPanel).
			Foreground(colorText).
			Border(lipgloss.NormalBorder(), false, true, false, false).
			BorderForeground(colorBorder)

	MenuSectionStyle = lipgloss.NewStyle().
				Foreground(colorSubtle).
				Bold(true).
				Padding(0, 1)

	MenuItemStyle = lipgloss.NewStyle().
			Foreground(colorText).
			Padding(0, 1)

	MenuItemActiveStyle = lipgloss.NewStyle().
				Background(colorAccentDark).
				Foreground(lipgloss.Color("#FFFFFF")).
				Bold(true).
				Padding(0, 1)

	MenuItemFocusedStyle = lipgloss.NewStyle().
				Background(colorSelectBg).
				Foreground(colorAccent).
				Padding(0, 1)

	MenuActionStyle = lipgloss.NewStyle().
			Foreground(colorAmber).
			Padding(0, 1)

	HeaderTitleStyle = lipgloss.NewStyle().
				Foreground(colorAccent).
				Bold(true)

	BtnStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#334155")).
			Foreground(colorText).
			Padding(0, 1)

	BtnPrimaryStyle = lipgloss.NewStyle().
			Background(colorAccentDark).
			Foreground(lipgloss.Color("#FFFFFF")).
			Bold(true).
			Padding(0, 1)

	BtnDangerStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#7F1D1D")).
			Foreground(lipgloss.Color("#FEE2E2")).
			Padding(0, 1)

	TableHeaderStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("#1E293B")).
				Foreground(colorAccent).
				Bold(true)

	TableRowSelectedStyle = lipgloss.NewStyle().
				Background(colorSelectBg).
				Foreground(lipgloss.Color("#FFFFFF")).
				Bold(true)

	TableRowStyle = lipgloss.NewStyle().
			Foreground(colorText)

	TableRowAltStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#CBD5E1"))

	StatusBarStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#0B1120")).
			Foreground(colorMuted).
			Padding(0, 1)

	CardStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	ModalBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorAccent).
			Background(colorPanel).
			Padding(1, 2)

	BadgeGreen = lipgloss.NewStyle().Foreground(colorGreen).Bold(true)
	BadgeAmber = lipgloss.NewStyle().Foreground(colorAmber).Bold(true)
	BadgeRed   = lipgloss.NewStyle().Foreground(colorRed).Bold(true)
	BadgeMuted = lipgloss.NewStyle().Foreground(colorMuted)
)
