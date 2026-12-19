package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"mikrotik-tui/internal/ros"
	"mikrotik-tui/internal/store"
	"mikrotik-tui/internal/ui"
)

func main() {
	host := flag.String("host", "", "MikroTik host or IP address")
	port := flag.String("port", "22", "SSH port")
	user := flag.String("user", "admin", "SSH username")
	pass := flag.String("password", "", "SSH password")
	key := flag.String("key", "", "Path to SSH private key (optional)")
	strictHost := flag.Bool("strict-host-key", false, "Reject unknown SSH host keys")
	demo := flag.Bool("demo", false, "Launch in offline demo mode with mock MikroTik routers")
	flag.Parse()

	connPath, err := store.DefaultPath()
	var connStore *store.Store
	if err == nil {
		connStore, err = store.Load(connPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not load saved connections: %v\n", err)
		}
	}

	cfg := ros.ConnectConfig{
		Host:     *host,
		Port:     *port,
		User:     *user,
		Password: *pass,
		KeyPath:  *key,
		Insecure: !*strictHost,
		Demo:     *demo,
	}

	autoConnect := *demo || (*host != "" && (*pass != "" || *key != ""))
	if *demo && cfg.Host == "" {
		cfg.Host = "192.168.88.1"
	}

	app := ui.NewApp(cfg, autoConnect, connStore)
	p := tea.NewProgram(
		app,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := p.Run(); err != nil {
		app.CloseAll()
		fmt.Fprintf(os.Stderr, "Error running WinTUI: %v\n", err)
		os.Exit(1)
	}
	app.CloseAll()
}
