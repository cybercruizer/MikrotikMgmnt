package ros

import (
	"fmt"
	"strings"
	"sync"
)

// DemoClient provides realistic RouterOS output for offline exploration & testing.
type DemoClient struct {
	mu       sync.Mutex
	cfg      ConnectConfig
	identity string
	hops     []string
	role     string // "core", "branch", "edge"
}

func NewDemoClient(cfg ConnectConfig, parentHops []string) *DemoClient {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		host = "192.168.88.1"
	}
	cfg.Host = host
	if strings.TrimSpace(cfg.Port) == "" {
		cfg.Port = "22"
	}
	if strings.TrimSpace(cfg.User) == "" {
		cfg.User = "admin"
	}

	role := "core"
	identity := "Core-RB4011"
	switch {
	case strings.Contains(host, "10.10.0.2") || strings.Contains(strings.ToLower(host), "branch"):
		role = "branch"
		identity = "Branch-hEX"
	case strings.Contains(host, "10.10.0.3") || strings.Contains(strings.ToLower(host), "edge"):
		role = "edge"
		identity = "Edge-CCR2004"
	case len(parentHops) == 2:
		role = "branch"
		identity = "Router-" + lastOctet(host)
	case len(parentHops) >= 3:
		role = "edge"
		identity = "Leaf-" + lastOctet(host)
	}

	hops := append([]string{}, parentHops...)
	hops = append(hops, identity)

	return &DemoClient{
		cfg:      cfg,
		identity: identity,
		hops:     hops,
		role:     role,
	}
}

func lastOctet(host string) string {
	parts := strings.Split(host, ".")
	if len(parts) == 4 {
		return parts[3]
	}
	return host
}

func (d *DemoClient) DialJump(cfg ConnectConfig) (Client, error) {
	return NewDemoClient(cfg, d.HopChain()), nil
}

func (d *DemoClient) Host() string        { return d.cfg.Host }
func (d *DemoClient) Port() string        { return d.cfg.Port }
func (d *DemoClient) User() string        { return d.cfg.User }
func (d *DemoClient) Identity() string    { d.mu.Lock(); defer d.mu.Unlock(); return d.identity }
func (d *DemoClient) SetIdentity(n string){ d.mu.Lock(); defer d.mu.Unlock(); d.identity = n }
func (d *DemoClient) IsDemo() bool        { return true }
func (d *DemoClient) Close() error        { return nil }

func (d *DemoClient) HopChain() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	cp := make([]string, len(d.hops))
	copy(cp, d.hops)
	return cp
}

func (d *DemoClient) Run(cmd string) (string, error) {
	c := strings.TrimSpace(strings.ToLower(cmd))

	switch {
	case strings.HasPrefix(c, "/system identity set"):
		kv := parseKeyValues(strings.TrimSpace(cmd[len("/system identity set"):]))
		if n := kv["name"]; n != "" {
			d.SetIdentity(n)
			return fmt.Sprintf("identity updated to %s\n", n), nil
		}
		return "", nil

	case strings.Contains(c, " set "):
		return fmt.Sprintf("(demo mode: applied) %s\n", cmd), nil

	case strings.Contains(c, " add "):
		return fmt.Sprintf("(demo mode: added) %s\n", cmd), nil

	case strings.HasPrefix(c, "/system identity print"):
		return fmt.Sprintf("  name: %s\n", d.Identity()), nil

	case strings.HasPrefix(c, "/system resource print"):
		if d.role == "branch" {
			return `                   uptime: 18d04h22m11s
                  version: 7.16.1 (stable)
               build-time: 2024-10-10 14:03:32
         factory-software: 6.49.10
              free-memory: 186.4MiB
             total-memory: 256.0MiB
                      cpu: MIPS 1004Kc V2.15
                cpu-count: 4
            cpu-frequency: 880MHz
                 cpu-load: 9%
           free-hdd-space: 8.2MiB
          total-hdd-space: 16.0MiB
        architecture-name: mmips
               board-name: hEX
                 platform: MikroTik
`, nil
		}
		if d.role == "edge" {
			return `                   uptime: 42d11h05m44s
                  version: 7.17 (stable)
               build-time: 2025-01-16 09:12:04
         factory-software: 7.8
              free-memory: 3.1GiB
             total-memory: 4.0GiB
                      cpu: ARM64
                cpu-count: 4
            cpu-frequency: 1700MHz
                 cpu-load: 24%
           free-hdd-space: 92.4MiB
          total-hdd-space: 128.0MiB
        architecture-name: arm64
               board-name: CCR2004-16G-2S+
                 platform: MikroTik
`, nil
		}
		return `                   uptime: 31d09h41m08s
                  version: 7.16.2 (stable)
               build-time: 2024-11-26 12:09:40
         factory-software: 7.1
              free-memory: 842.6MiB
             total-memory: 1024.0MiB
                      cpu: ARMv7
                cpu-count: 4
            cpu-frequency: 1400MHz
                 cpu-load: 14%
           free-hdd-space: 398.1MiB
          total-hdd-space: 512.0MiB
        architecture-name: arm
               board-name: RB4011iGS+
                 platform: MikroTik
`, nil

	case strings.HasPrefix(c, "/interface bridge print"):
		return `Flags: X - disabled, R - running
 0 R name="bridge-lan" mtu=auto actual-mtu=1500 l2mtu=1592 arp=enabled mac-address=DC:2C:6E:11:22:33 protocol-mode=rstp fast-forward=yes
 1 R name="bridge-mgmt" mtu=auto actual-mtu=1500 l2mtu=1592 arp=enabled mac-address=DC:2C:6E:11:22:34 protocol-mode=rstp fast-forward=yes
`, nil

	case strings.HasPrefix(c, "/interface print"):
		return ` 0 R  comment=WAN-ISP name=sfp-sfpplus1 default-name=sfp-sfpplus1 type=ether mtu=1500 actual-mtu=1500 mac-address=DC:2C:6E:11:22:01 link-downs=0
 1 R  comment=Uplink-Branch name=ether1 default-name=ether1 type=ether mtu=1500 actual-mtu=1500 mac-address=DC:2C:6E:11:22:02 link-downs=1
 2 R  comment=Uplink-Edge name=ether2 default-name=ether2 type=ether mtu=1500 actual-mtu=1500 mac-address=DC:2C:6E:11:22:03 link-downs=0
 3 R  comment=Office-LAN name=ether3 default-name=ether3 type=ether mtu=1500 actual-mtu=1500 mac-address=DC:2C:6E:11:22:04 link-downs=2
 4    comment=Spare-Port name=ether4 default-name=ether4 type=ether mtu=1500 actual-mtu=1500 mac-address=DC:2C:6E:11:22:05 link-downs=0
 5 R  comment=LAN-Bridge name=bridge-lan type=bridge mtu=auto actual-mtu=1500 mac-address=DC:2C:6E:11:22:33 link-downs=0
 6 R  comment=MGMT-VLAN name=vlan10-mgmt type=vlan mtu=1500 actual-mtu=1500 mac-address=DC:2C:6E:11:22:02 link-downs=0
 7 R  comment=Site-Tunnel name=wg-hq type=wg mtu=1420 actual-mtu=1420 link-downs=0
`, nil

	case strings.HasPrefix(c, "/ip address print"):
		return fmt.Sprintf(` 0   address=203.0.113.2/30 network=203.0.113.0 interface=sfp-sfpplus1 actual-interface=sfp-sfpplus1 comment=WAN
 1   address=192.168.88.1/24 network=192.168.88.0 interface=bridge-lan actual-interface=bridge-lan comment=LAN
 2   address=10.10.0.1/24 network=10.10.0.0 interface=vlan10-mgmt actual-interface=vlan10-mgmt comment=MGMT
 3 D address=%s/24 network=10.10.0.0 interface=ether1 actual-interface=ether1 comment=Router-Link
`, d.Host()), nil

	case strings.HasPrefix(c, "/ip route print"):
		return ` 0  As comment=Default-WAN dst-address=0.0.0.0/0 gateway=203.0.113.1 routing-table=main distance=1 scope=30
 1  Dc dst-address=10.10.0.0/24 gateway=vlan10-mgmt routing-table=main distance=0 scope=10
 2  As comment=Branch-Subnet dst-address=192.168.10.0/24 gateway=10.10.0.2 routing-table=main distance=1 scope=30
 3  As comment=Edge-Subnet dst-address=192.168.20.0/24 gateway=10.10.0.3 routing-table=main distance=1 scope=30
 4  Dc dst-address=192.168.88.0/24 gateway=bridge-lan routing-table=main distance=0 scope=10
 5  Dc dst-address=203.0.113.0/30 gateway=sfp-sfpplus1 routing-table=main distance=0 scope=10
`, nil

	case strings.HasPrefix(c, "/ip dhcp-server lease print"):
		return ` 0   address=192.168.88.101 mac-address=A4:5E:60:11:AA:01 host-name=Admin-Laptop server=defconf status=bound expires-after=9m42s
 1   address=192.168.88.102 mac-address=B8:27:EB:22:BB:02 host-name=NOC-Monitor server=defconf status=bound expires-after=8m15s
 2   address=192.168.88.110 mac-address=DC:2C:6E:44:CC:03 host-name=AP-Lobby server=defconf status=bound expires-after=9m58s
 3 X address=192.168.88.150 mac-address=00:11:22:33:44:55 host-name=Printer-Old server=defconf status=waiting comment=Disabled
`, nil

	case strings.HasPrefix(c, "/ip arp print"):
		return ` 0 DC address=10.10.0.2 mac-address=48:8F:5A:AA:10:02 interface=ether1 status=reachable
 1 DC address=10.10.0.3 mac-address=2C:C8:1B:BB:20:03 interface=ether2 status=reachable
 2 DC address=192.168.88.101 mac-address=A4:5E:60:11:AA:01 interface=bridge-lan status=reachable
 3 DC address=203.0.113.1 mac-address=00:1B:21:99:00:01 interface=sfp-sfpplus1 status=stale
`, nil

	case strings.HasPrefix(c, "/ip neighbor print"):
		return ` 0 interface=ether1 address=10.10.0.2 mac-address=48:8F:5A:AA:10:02 identity=Branch-hEX platform=MikroTik version=7.16.1 board=hEX uptime=18d4h22m
 1 interface=ether2 address=10.10.0.3 mac-address=2C:C8:1B:BB:20:03 identity=Edge-CCR2004 platform=MikroTik version=7.17 board=CCR2004-16G-2S+ uptime=42d11h5m
 2 interface=bridge-lan address=192.168.88.110 mac-address=DC:2C:6E:44:CC:03 identity=AP-Lobby platform=MikroTik version=7.15.3 board=cAP-ax uptime=12d2h10m
`, nil

	case strings.HasPrefix(c, "/ip firewall filter print"):
		return ` 0   chain=input action=accept connection-state=established,related,untracked comment="accept established/related"
 1   chain=input action=drop connection-state=invalid comment="drop invalid"
 2   chain=input action=accept protocol=icmp comment="accept ICMP"
 3   chain=input action=accept protocol=tcp dst-port=22,8291 src-address=10.10.0.0/24 comment="allow MGMT SSH/WinBox"
 4   chain=input action=drop in-interface=sfp-sfpplus1 comment="drop WAN input"
 5   chain=forward action=fasttrack-connection connection-state=established,related comment="fasttrack"
`, nil

	case strings.HasPrefix(c, "/ip firewall nat print"):
		return ` 0   chain=srcnat action=masquerade out-interface=sfp-sfpplus1 comment="defconf: masquerade"
 1   chain=dstnat action=dst-nat protocol=tcp dst-port=8443 to-addresses=192.168.88.10 to-ports=443 comment="Reverse Proxy"
`, nil

	case strings.HasPrefix(c, "/user print"):
		return ` 0   name=admin group=full address=10.10.0.0/24 last-logged-in=2026-12-19 12:30:11 comment="Default admin"
 1   name=noc-ro group=read address=192.168.88.0/24 last-logged-in=2026-12-19 11:12:04 comment="Monitoring"
 2 X name=temp group=write comment="Old vendor"
`, nil

	case strings.HasPrefix(c, "/log print"):
		return ` 0 time=12:15:02 topics=system,info,account message="user admin logged in from 10.10.0.5 via ssh"
 1 time=12:18:44 topics=interface,info message="ether1 link up (speed 1G, full duplex)"
 2 time=12:22:19 topics=dhcp,info message="defconf assigned 192.168.88.101 for A4:5E:60:11:AA:01 Admin-Laptop"
 3 time=12:29:51 topics=firewall,info message="input: in:sfp-sfpplus1 out:(unknown 0), proto TCP (SYN), 198.51.100.44:51234->203.0.113.2:22"
 4 time=12:35:10 topics=system,info message="ssh forwarding active for jump session"
`, nil

	case strings.HasPrefix(c, "/ping"):
		fields := strings.Fields(cmd)
		target := "8.8.8.8"
		if len(fields) >= 2 {
			target = fields[1]
		}
		return fmt.Sprintf(`  SEQ HOST                                     SIZE TTL TIME       STATUS
    0 %-40s 56  56 11ms230us
    1 %-40s 56  56 10ms845us
    2 %-40s 56  56 11ms012us
    3 %-40s 56  56 10ms910us
    sent=4 received=4 packet-loss=0%% min-rtt=10ms845us avg-rtt=10ms999us max-rtt=11ms230us
`, target, target, target, target), nil

	default:
		return fmt.Sprintf("[%s@%s] > %s\n(demo mode: executed mock command)\n", d.User(), d.Identity(), cmd), nil
	}
}
