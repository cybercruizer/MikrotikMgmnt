package ui

// ZoneKind identifies what kind of UI element a mouse click hit.
type ZoneKind int

const (
	ZoneNone ZoneKind = iota
	ZoneTab
	ZoneTabClose
	ZoneNewConnect
	ZoneNewJump
	ZoneOpenSaved
	ZoneMenuItem
	ZoneRefresh
	ZoneJumpSelected
	ZoneAddOpen
	ZoneEditOpen
	ZoneEditField
	ZoneEditApply
	ZoneEditToggle
	ZoneEditCancel
	ZoneTableRow
	ZonePingRun
	ZoneTerminalRun
	ZoneModalSubmit
	ZoneModalCancel
	ZoneModalDemo
	ZoneModalSaveProfile
	ZoneModalToggleInsecure
	ZoneModalField
	ZoneMgrRow
	ZoneMgrAdd
	ZoneMgrEdit
	ZoneMgrDelete
	ZoneMgrConnect
	ZoneMgrJump
	ZoneMgrClose
	ZoneMgrField
	ZoneMgrToggleVia
	ZoneMgrToggleSavePw
	ZoneMgrToggleInsecure
	ZoneMgrSave
	ZoneMgrCancel
	ZoneStatusQuit
)

type hitZone struct {
	kind  ZoneKind
	x1    int
	y1    int
	x2    int // inclusive
	y2    int // inclusive
	index int
	label string
}

// ZoneMap stores clickable regions for the current rendered frame.
type ZoneMap struct {
	zones []hitZone
}

func (z *ZoneMap) Reset() {
	z.zones = z.zones[:0]
}

func (z *ZoneMap) Add(kind ZoneKind, x1, y1, x2, y2, index int, label string) {
	if x2 < x1 || y2 < y1 {
		return
	}
	z.zones = append(z.zones, hitZone{
		kind:  kind,
		x1:    x1,
		y1:    y1,
		x2:    x2,
		y2:    y2,
		index: index,
		label: label,
	})
}

// Hit finds the topmost (most recently added) zone covering (x, y).
func (z *ZoneMap) Hit(x, y int) (hitZone, bool) {
	for i := len(z.zones) - 1; i >= 0; i-- {
		hz := z.zones[i]
		if x >= hz.x1 && x <= hz.x2 && y >= hz.y1 && y <= hz.y2 {
			return hz, true
		}
	}
	return hitZone{}, false
}
