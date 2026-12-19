# WinTUI — MikroTik SSH TUI Manager (Go)

A WinBox-friendly terminal management interface for MikroTik RouterOS written in Go using SSH (`golang.org/x/crypto/ssh`), Bubble Tea, and Lip Gloss.

## Features

- **WinBox-friendly Menu**: Sidebar grouped like WinBox:
  - **Dashboard** (Identity, Board, RouterOS Version, CPU Load, Memory, Storage, Uptime, Hop Chain)
  - **Interfaces** & **Bridge**
  - **IP**: Addresses, Routes, DHCP Leases, ARP, Firewall Filter, Firewall NAT, **Neighbors**
  - **System**: Resources, Users, Log
  - **Tools**: Ping, **New Terminal** (interactive RouterOS CLI runner)
- **Full Mouse Support**:
  - Click sidebar items, top window tabs, close (`×`) buttons, `[+ Connect]`, `[⤳ SSH via this]`, `[↻ Refresh]`, modal inputs/checkbox/buttons, and table rows
  - Mouse wheel scrolling in sidebar, tables, and terminal log
  - **Double-click a Neighbor row** to open the **Jump SSH** modal pre-filled with that router's IP
- **Multi-Window SSH Jumping (via current MikroTik)**:
  - Connect to another MikroTik router *through* the currently active router's SSH session using TCP tunneling (`ssh.Client.Dial("tcp", target)`), opening it in a **new tab/window**
  - Supports multi-hop chaining (`local → Core-RB4011 → Branch-hEX → Edge-CCR2004`)
  - Tracks and displays the live hop chain in the Dashboard and bottom status bar
- **Connection Management (Saved Routers / Address Book)**:
  - Open with **`★ Saved`** in the top bar or press `s` / `Ctrl+B`
  - Add, Edit, Delete, Filter, and double-click saved MikroTik profiles
  - Persisted to your OS config dir (`%APPDATA%\mikrotik-tui\connections.json` on Windows, `~/.config/mikrotik-tui/connections.json` on Linux/macOS) with `0600` permissions
  - Optional **password saving** (off by default) and **Jump Via** parent router for **automatic multi-hop SSH** (reuses an already-open parent SSH window when available)
  - Click **`★ Save`** inside the Connect modal to bookmark a router in one click
- **Demo Mode (`--demo`)**: Explore the full UI and test multi-window jump connections offline with realistic mock RouterOS routers.

## Prerequisites on MikroTik (for Jump SSH)

To tunnel SSH from Router A to Router B through Router A, enable SSH forwarding on Router A:

```routeros
/ip ssh set forwarding-enabled=both
```

*(or `forwarding-enabled=remote` depending on RouterOS version and policy).*

## Usage

```powershell
# Launch interactive login modal
go run .

# Connect directly via CLI flags
go run . --host 192.168.88.1 --port 22 --user admin --password yourpass

# Connect using an SSH private key
go run . --host 192.168.88.1 --user admin --key ~/.ssh/id_ed25519

# Try offline demo mode (supports jumping to Neighbors in new windows)
go run . --demo
```

Or run the built binary:

```powershell
go build -o mikrotik-tui.exe .
.\mikrotik-tui.exe --demo
```

## Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `Tab` | Cycle focus (Sidebar → Content → Input) |
| `↑` / `↓` or `j` / `k` | Navigate sidebar or table rows |
| `Enter` | Open selected menu item (or on Neighbors row: Jump SSH modal) |
| `/` | Filter rows in current table |
| `r` | Refresh current view |
| `n` or `Ctrl+N` | Open **SSH via this** jump dialog (new window) |
| `Ctrl+T` | Open direct **Connect** dialog (new window) |
| `Ctrl+W` | Close active window / disconnect |
| `1`–`9` or `Ctrl+←`/`→` | Switch between open router windows |
| `q` or `Ctrl+C` | Quit and close all SSH sessions |
