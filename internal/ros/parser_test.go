package ros

import "testing"

func TestParseTerseInterfaces(t *testing.T) {
	sample := ` 0 R  comment="WAN ISP" name=sfp-sfpplus1 type=ether mtu=1500 mac-address=DC:2C:6E:11:22:01
 1    name=ether4 type=ether mtu=1500 mac-address=DC:2C:6E:11:22:05`

	tbl := ParseTerse(sample, []string{"#", "flags", "name", "type", "mtu", "comment"})
	if len(tbl.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(tbl.Rows))
	}
	if tbl.Rows[0]["flags"] != "R" {
		t.Errorf("expected flag R, got %q", tbl.Rows[0]["flags"])
	}
	if tbl.Rows[0]["comment"] != "WAN ISP" {
		t.Errorf("expected quoted comment 'WAN ISP', got %q", tbl.Rows[0]["comment"])
	}
	if tbl.Rows[1]["name"] != "ether4" {
		t.Errorf("expected name ether4, got %q", tbl.Rows[1]["name"])
	}
	if tbl.Rows[1]["flags"] != "" {
		t.Errorf("expected empty flag for row 1, got %q", tbl.Rows[1]["flags"])
	}
}

func TestParseTerseNeighbors(t *testing.T) {
	sample := ` 0 interface=ether1 address=10.10.0.2 mac-address=48:8F:5A:AA:10:02 identity=Branch-hEX board=hEX version=7.16.1`
	tbl := ParseTerse(sample, []string{"#", "identity", "address", "interface", "board", "version"})
	if len(tbl.Rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(tbl.Rows))
	}
	if tbl.Rows[0]["identity"] != "Branch-hEX" || tbl.Rows[0]["address"] != "10.10.0.2" {
		t.Errorf("unexpected neighbor row: %+v", tbl.Rows[0])
	}
}

func TestParseKeyValueLines(t *testing.T) {
	sample := `                   uptime: 31d09h41m08s
                  version: 7.16.2 (stable)
                 cpu-load: 14%`
	pairs := ParseKeyValueLines(sample)
	if len(pairs) != 3 {
		t.Fatalf("expected 3 pairs, got %d", len(pairs))
	}
	if pairs[0][0] != "uptime" || pairs[0][1] != "31d09h41m08s" {
		t.Errorf("unexpected pair: %+v", pairs[0])
	}
}

func TestBuildSetCommand(t *testing.T) {
	cmd, err := BuildSetCommand("/ip address set", "0", [][2]string{
		{"comment", `Office "LAN" $1`},
		{"address", "192.168.88.1/24"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `/ip address set 0 comment="Office \"LAN\" \$1" address="192.168.88.1/24"`
	if cmd != want {
		t.Errorf("got %q, want %q", cmd, want)
	}
}

func TestParseTerseUnquotedSpaces(t *testing.T) {
	sample := ` 0 R  comment=Main WAN Uplink name=ether1 - ISP type=ether mtu=1500 mac-address=DC:2C:6E:11:22:01`
	tbl := ParseTerse(sample, []string{"#", "flags", "name", "type", "mtu", "comment"})
	if len(tbl.Rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(tbl.Rows))
	}
	if tbl.Rows[0]["name"] != "ether1 - ISP" {
		t.Errorf("expected name 'ether1 - ISP', got %q", tbl.Rows[0]["name"])
	}
	if tbl.Rows[0]["comment"] != "Main WAN Uplink" {
		t.Errorf("expected comment 'Main WAN Uplink', got %q", tbl.Rows[0]["comment"])
	}
	if tbl.Rows[0]["type"] != "ether" {
		t.Errorf("expected type 'ether', got %q", tbl.Rows[0]["type"])
	}
}

func TestBuildAddCommand(t *testing.T) {
	cmd, err := BuildAddCommand("/ip address add", [][2]string{
		{"address", "10.20.30.1/24"},
		{"interface", "ether2 - LAN"},
		{"comment", ""},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := `/ip address add address="10.20.30.1/24" interface="ether2 - LAN"`
	if cmd != want {
		t.Errorf("got %q, want %q", cmd, want)
	}
}

func TestCleanPTYOutput(t *testing.T) {
	raw := "/system identity print\n  name: Branch-hEX\n[admin@Branch-hEX] > "
	got := cleanPTYOutput(raw, "/system identity print")
	if got != "name: Branch-hEX" {
		t.Errorf("got %q, want %q", got, "name: Branch-hEX")
	}
}
