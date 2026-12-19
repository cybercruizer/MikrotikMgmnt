package ros

import (
	"fmt"
	"strings"
)

// ViewID identifies a WinBox-style sidebar screen.
type ViewID string

const (
	ViewDashboard      ViewID = "dashboard"
	ViewInterfaces     ViewID = "interfaces"
	ViewBridge         ViewID = "bridge"
	ViewIPAddress      ViewID = "ip_address"
	ViewIPRoute        ViewID = "ip_route"
	ViewDHCPLease      ViewID = "dhcp_lease"
	ViewARP            ViewID = "arp"
	ViewFirewallFilter ViewID = "fw_filter"
	ViewFirewallNAT    ViewID = "fw_nat"
	ViewNeighbors      ViewID = "neighbors"
	ViewResources      ViewID = "resources"
	ViewUsers          ViewID = "users"
	ViewLog            ViewID = "log"
	ViewPing           ViewID = "ping"
	ViewTerminal       ViewID = "terminal"
	ViewActionJump     ViewID = "action_jump"
	ViewActionClose    ViewID = "action_close"
)

// MenuItem represents an entry in the WinBox-style sidebar.
type MenuItem struct {
	ID         ViewID
	Label      string
	Section    string // Visual group heading
	Icon       string
	Command    string
	SetCommand string   // RouterOS set prefix, e.g. "/ip address set"
	AddCommand string   // RouterOS add prefix, e.g. "/ip address add"
	AddFields  []string // Fields shown in the Add modal
	AddLabel   string   // Optional friendly label (e.g. "VLAN Interface")
	Columns    []string // Preferred column order for parsed tables
	IsAction   bool
	IsHeader   bool
}

// DefaultMenu returns the WinBox-friendly navigation menu.
func DefaultMenu() []MenuItem {
	return []MenuItem{
		{ID: ViewDashboard, Label: "Dashboard", Icon: "*", Command: "/system resource print", SetCommand: "/system identity set"},
		{ID: ViewInterfaces, Label: "Interfaces", Icon: "=", Command: "/interface print terse without-paging", SetCommand: "/interface set", AddCommand: "/interface vlan add", AddLabel: "VLAN Interface", AddFields: []string{"name", "vlan-id", "interface", "mtu", "comment"}, Columns: []string{"#", "flags", "name", "type", "mtu", "mac-address", "link-downs", "comment"}},
		{ID: ViewBridge, Label: "Bridge", Icon: "#", Command: "/interface bridge print terse without-paging", SetCommand: "/interface bridge set", AddCommand: "/interface bridge add", AddLabel: "Bridge", AddFields: []string{"name", "mtu", "protocol-mode", "comment"}, Columns: []string{"#", "flags", "name", "actual-mtu", "protocol-mode", "mac-address", "comment"}},

		{IsHeader: true, Section: "IP"},
		{ID: ViewIPAddress, Label: "Addresses", Icon: "-", Command: "/ip address print terse without-paging", SetCommand: "/ip address set", AddCommand: "/ip address add", AddLabel: "IP Address", AddFields: []string{"address", "interface", "comment"}, Columns: []string{"#", "flags", "address", "network", "interface", "comment"}},
		{ID: ViewIPRoute, Label: "Routes", Icon: "-", Command: "/ip route print terse without-paging", SetCommand: "/ip route set", AddCommand: "/ip route add", AddLabel: "IP Route", AddFields: []string{"dst-address", "gateway", "distance", "routing-table", "comment"}, Columns: []string{"#", "flags", "dst-address", "gateway", "routing-table", "distance", "comment"}},
		{ID: ViewDHCPLease, Label: "DHCP Leases", Icon: "-", Command: "/ip dhcp-server lease print terse without-paging", SetCommand: "/ip dhcp-server lease set", AddCommand: "/ip dhcp-server lease add", AddLabel: "DHCP Lease", AddFields: []string{"address", "mac-address", "server", "comment"}, Columns: []string{"#", "flags", "address", "mac-address", "host-name", "status", "server", "expires-after"}},
		{ID: ViewARP, Label: "ARP", Icon: "-", Command: "/ip arp print terse without-paging", SetCommand: "/ip arp set", AddCommand: "/ip arp add", AddLabel: "ARP Entry", AddFields: []string{"address", "mac-address", "interface", "comment"}, Columns: []string{"#", "flags", "address", "mac-address", "interface", "status"}},
		{ID: ViewFirewallFilter, Label: "Firewall Filter", Icon: "-", Command: "/ip firewall filter print terse without-paging", SetCommand: "/ip firewall filter set", AddCommand: "/ip firewall filter add", AddLabel: "Firewall Filter Rule", AddFields: []string{"chain", "action", "protocol", "dst-port", "src-address", "in-interface", "out-interface", "comment"}, Columns: []string{"#", "flags", "chain", "action", "protocol", "dst-port", "src-address", "comment"}},
		{ID: ViewFirewallNAT, Label: "Firewall NAT", Icon: "-", Command: "/ip firewall nat print terse without-paging", SetCommand: "/ip firewall nat set", AddCommand: "/ip firewall nat add", AddLabel: "Firewall NAT Rule", AddFields: []string{"chain", "action", "protocol", "dst-port", "out-interface", "to-addresses", "to-ports", "comment"}, Columns: []string{"#", "flags", "chain", "action", "out-interface", "dst-port", "to-addresses", "comment"}},
		{ID: ViewNeighbors, Label: "Neighbors", Icon: "@", Command: "/ip neighbor print terse without-paging", Columns: []string{"#", "identity", "address", "interface", "board", "version", "mac-address", "uptime"}},

		{IsHeader: true, Section: "SYSTEM"},
		{ID: ViewResources, Label: "Resources", Icon: "-", Command: "/system resource print", SetCommand: "/system identity set"},
		{ID: ViewUsers, Label: "Users", Icon: "-", Command: "/user print terse without-paging", SetCommand: "/user set", AddCommand: "/user add", AddLabel: "User", AddFields: []string{"name", "group", "password", "address", "comment"}, Columns: []string{"#", "flags", "name", "group", "address", "last-logged-in", "comment"}},
		{ID: ViewLog, Label: "Log", Icon: "-", Command: "/log print terse without-paging", Columns: []string{"#", "time", "topics", "message"}},

		{IsHeader: true, Section: "TOOLS"},
		{ID: ViewPing, Label: "Ping", Icon: "~", Command: "/ping 8.8.8.8 count=4"},
		{ID: ViewTerminal, Label: "New Terminal", Icon: ">", Command: ""},

		{IsHeader: true, Section: "SESSION"},
		{ID: ViewActionJump, Label: "SSH via this...", Icon: "^", IsAction: true},
		{ID: ViewActionClose, Label: "Disconnect", Icon: "x", IsAction: true},
	}
}

// EscapeValue safely quotes a value for RouterOS CLI `set` commands.
func EscapeValue(v string) string {
	escaped := strings.ReplaceAll(v, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	escaped = strings.ReplaceAll(escaped, `$`, `\$`)
	return `"` + escaped + `"`
}

// BuildSetCommand builds a RouterOS `set` command from a prefix, optional item index, and changed key/values.
// For singleton commands like `/system identity set`, pass empty rowIdx.
func BuildSetCommand(setPrefix, rowIdx string, changes [][2]string) (string, error) {
	prefix := strings.TrimSpace(setPrefix)
	if prefix == "" {
		return "", fmt.Errorf("this view is read-only")
	}
	if len(changes) == 0 {
		return "", fmt.Errorf("no changes to apply")
	}
	var parts []string
	parts = append(parts, prefix)
	if strings.TrimSpace(rowIdx) != "" {
		parts = append(parts, strings.TrimSpace(rowIdx))
	}
	for _, kv := range changes {
		k := strings.TrimSpace(kv[0])
		if k == "" || k == "#" || k == "flags" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%s", k, EscapeValue(kv[1])))
	}
	if len(parts) <= 1 || (strings.TrimSpace(rowIdx) != "" && len(parts) <= 2) {
		return "", fmt.Errorf("no editable fields changed")
	}
	return strings.Join(parts, " "), nil
}

// BuildAddCommand builds a RouterOS `add` command from a prefix and non-empty key/value pairs.
func BuildAddCommand(addPrefix string, values [][2]string) (string, error) {
	prefix := strings.TrimSpace(addPrefix)
	if prefix == "" {
		return "", fmt.Errorf("adding items is not supported in this view")
	}
	parts := []string{prefix}
	for _, kv := range values {
		k := strings.TrimSpace(kv[0])
		v := strings.TrimSpace(kv[1])
		if k == "" || v == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%s", k, EscapeValue(v)))
	}
	if len(parts) <= 1 {
		return "", fmt.Errorf("enter at least one field value")
	}
	return strings.Join(parts, " "), nil
}

// FindMenuItem returns the menu item for a ViewID.
func FindMenuItem(id ViewID) (MenuItem, bool) {
	for _, item := range DefaultMenu() {
		if !item.IsHeader && item.ID == id {
			return item, true
		}
	}
	return MenuItem{}, false
}
