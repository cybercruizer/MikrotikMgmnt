package ros

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// ConnectConfig holds SSH connection parameters for a MikroTik router.
type ConnectConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	KeyPath  string
	Insecure bool
	Demo     bool
}

// Address returns host:port with default SSH port 22.
func (c ConnectConfig) Address() string {
	host := strings.TrimSpace(c.Host)
	port := strings.TrimSpace(c.Port)
	if port == "" {
		port = "22"
	}
	if strings.Contains(host, ":") {
		// Check if already host:port or IPv6
		if _, _, err := net.SplitHostPort(host); err == nil {
			return host
		}
		return fmt.Sprintf("[%s]:%s", host, port)
	}
	return fmt.Sprintf("%s:%s", host, port)
}

// Client is an active RouterOS SSH session (real or demo).
type Client interface {
	Run(cmd string) (string, error)
	DialJump(cfg ConnectConfig) (Client, error)
	Host() string
	Port() string
	User() string
	Identity() string
	SetIdentity(name string)
	HopChain() []string
	IsDemo() bool
	Close() error
}

func buildSSHConfig(cfg ConnectConfig) (*ssh.ClientConfig, error) {
	var authMethods []ssh.AuthMethod

	if strings.TrimSpace(cfg.KeyPath) != "" {
		keyPath := strings.TrimSpace(cfg.KeyPath)
		if strings.HasPrefix(keyPath, "~") {
			if home, err := os.UserHomeDir(); err == nil {
				keyPath = filepath.Join(home, strings.TrimPrefix(keyPath, "~"))
			}
		}
		keyBytes, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, fmt.Errorf("read private key: %w", err)
		}
		var signer ssh.Signer
		if cfg.Password != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(cfg.Password))
			if err != nil {
				// Fallback to unencrypted key + password auth
				signer, err = ssh.ParsePrivateKey(keyBytes)
			}
		} else {
			signer, err = ssh.ParsePrivateKey(keyBytes)
		}
		if err != nil {
			return nil, fmt.Errorf("parse private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	if cfg.Password != "" {
		authMethods = append(authMethods, ssh.Password(cfg.Password))
		authMethods = append(authMethods, ssh.KeyboardInteractive(
			func(user, instruction string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					answers[i] = cfg.Password
				}
				return answers, nil
			},
		))
	}

	if len(authMethods) == 0 {
		// Try password auth with empty password (RouterOS default lab setups)
		authMethods = append(authMethods, ssh.Password(""))
	}

	user := strings.TrimSpace(cfg.User)
	if user == "" {
		user = "admin"
	}

	// HostKeyCallback: RouterOS routers in field/lab environments often don't have entries in known_hosts.
	// We default to InsecureIgnoreHostKey when Insecure is true; otherwise warn/reject?
	// Users can toggle host-key verification off directly in the connect modal (on by default for WinBox convenience).
	hostKeyCallback := ssh.InsecureIgnoreHostKey()
	if !cfg.Insecure {
		hostKeyCallback = func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			return fmt.Errorf("strict host key check enabled for %s (fingerprint %s): enable 'Ignore Host Key' to connect", hostname, ssh.FingerprintSHA256(key))
		}
	}

	// Include modern algorithms first (SetDefaults), then legacy algorithms
	// so older MikroTik RouterOS v6/v7 routers offering only ssh-rsa / ssh-dss connect.
	var sshBase ssh.Config
	sshBase.SetDefaults()
	sshBase.KeyExchanges = appendUnique(sshBase.KeyExchanges,
		"diffie-hellman-group-exchange-sha256",
		"diffie-hellman-group14-sha1",
		"diffie-hellman-group-exchange-sha1",
		"diffie-hellman-group1-sha1",
	)
	sshBase.Ciphers = appendUnique(sshBase.Ciphers,
		"aes128-cbc",
		"aes192-cbc",
		"aes256-cbc",
		"3des-cbc",
	)

	hostKeyAlgos := []string{
		ssh.KeyAlgoED25519,
		ssh.KeyAlgoECDSA256,
		ssh.KeyAlgoECDSA384,
		ssh.KeyAlgoECDSA521,
		ssh.KeyAlgoRSASHA512,
		ssh.KeyAlgoRSASHA256,
		ssh.KeyAlgoRSA,
		ssh.KeyAlgoDSA,
	}

	return &ssh.ClientConfig{
		Config:            sshBase,
		User:              user,
		Auth:              authMethods,
		HostKeyAlgorithms: hostKeyAlgos,
		HostKeyCallback:   hostKeyCallback,
		Timeout:           10 * time.Second,
	}, nil
}

func appendUnique(base []string, extras ...string) []string {
	seen := make(map[string]bool, len(base))
	for _, s := range base {
		seen[s] = true
	}
	for _, e := range extras {
		if !seen[e] {
			base = append(base, e)
			seen[e] = true
		}
	}
	return base
}

// RealSSHClient manages a live SSH connection to a MikroTik router.
type RealSSHClient struct {
	mu       sync.Mutex
	ssh      *ssh.Client
	cfg      ConnectConfig
	identity string
	hops     []string
}

// Connect establishes a direct SSH connection to a MikroTik router.
func Connect(cfg ConnectConfig) (Client, error) {
	if cfg.Demo {
		return NewDemoClient(cfg, []string{"local"}), nil
	}

	sshCfg, err := buildSSHConfig(cfg)
	if err != nil {
		return nil, err
	}

	addr := cfg.Address()
	conn, err := ssh.Dial("tcp", addr, sshCfg)
	if err != nil {
		return nil, fmt.Errorf("ssh dial %s: %w", addr, err)
	}

	c := &RealSSHClient{
		ssh:      conn,
		cfg:      cfg,
		identity: strings.TrimSpace(cfg.Host),
		hops:     []string{"local", strings.TrimSpace(cfg.Host)},
	}

	// Best-effort identity fetch
	if out, err := c.Run("/system identity print"); err == nil {
		if id := parseIdentity(out); id != "" {
			c.identity = id
			c.hops[len(c.hops)-1] = id
		}
	}

	return c, nil
}

// DialJump connects to another MikroTik router by tunneling TCP through THIS SSH session.
// Enables multi-hop chaining (Router A -> Router B -> Router C).
func (c *RealSSHClient) DialJump(cfg ConnectConfig) (Client, error) {
	if cfg.Demo {
		return NewDemoClient(cfg, c.HopChain()), nil
	}

	sshCfg, err := buildSSHConfig(cfg)
	if err != nil {
		return nil, err
	}

	targetAddr := cfg.Address()
	tunnelConn, err := c.ssh.Dial("tcp", targetAddr)
	if err != nil {
		// Automatic fallback: use RouterOS's built-in `/system ssh` inside a PTY session
		// on the parent router when TCP port forwarding (`forwarding-enabled`) is disabled.
		fallback, fbErr := dialJumpInteractive(c.ssh, c.HopChain(), cfg)
		if fbErr == nil {
			return fallback, nil
		}
		return nil, fmt.Errorf("jump via %s to %s failed: tunnel error (%v); /system ssh fallback error (%v)", c.identity, targetAddr, err, fbErr)
	}

	ncc, chans, reqs, err := ssh.NewClientConn(tunnelConn, targetAddr, sshCfg)
	if err != nil {
		_ = tunnelConn.Close()
		return nil, fmt.Errorf("ssh handshake to %s via %s failed: %w", targetAddr, c.identity, err)
	}

	nextSSH := ssh.NewClient(ncc, chans, reqs)
	hops := append([]string{}, c.hops...)
	hops = append(hops, strings.TrimSpace(cfg.Host))

	nextClient := &RealSSHClient{
		ssh:      nextSSH,
		cfg:      cfg,
		identity: strings.TrimSpace(cfg.Host),
		hops:     hops,
	}

	if out, err := nextClient.Run("/system identity print"); err == nil {
		if id := parseIdentity(out); id != "" {
			nextClient.identity = id
			nextClient.hops[len(nextClient.hops)-1] = id
		}
	}

	return nextClient, nil
}

// Run executes a RouterOS CLI command over a new SSH session.
func (c *RealSSHClient) Run(cmd string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.ssh == nil {
		return "", fmt.Errorf("connection closed")
	}

	session, err := c.ssh.NewSession()
	if err != nil {
		return "", fmt.Errorf("new ssh session: %w", err)
	}
	defer session.Close()

	// Disable pager/colors in RouterOS CLI when possible
	out, err := session.CombinedOutput(cmd)
	cleaned := stripANSI(string(out))
	if err != nil {
		if strings.TrimSpace(cleaned) != "" {
			return cleaned, err
		}
		return "", fmt.Errorf("command failed: %w", err)
	}
	return cleaned, nil
}

func (c *RealSSHClient) Host() string {
	return c.cfg.Host
}

func (c *RealSSHClient) Port() string {
	if strings.TrimSpace(c.cfg.Port) == "" {
		return "22"
	}
	return c.cfg.Port
}

func (c *RealSSHClient) User() string {
	if strings.TrimSpace(c.cfg.User) == "" {
		return "admin"
	}
	return c.cfg.User
}

func (c *RealSSHClient) Identity() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.identity
}

func (c *RealSSHClient) SetIdentity(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.identity = name
	if len(c.hops) > 0 {
		c.hops[len(c.hops)-1] = name
	}
}

func (c *RealSSHClient) HopChain() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make([]string, len(c.hops))
	copy(cp, c.hops)
	return cp
}

func (c *RealSSHClient) IsDemo() bool {
	return false
}

func (c *RealSSHClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ssh == nil {
		return nil
	}
	err := c.ssh.Close()
	c.ssh = nil
	return err
}

func parseIdentity(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "name:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "name:"))
		}
	}
	return ""
}

// stripANSI removes terminal escape sequences RouterOS may emit.
func stripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && !((s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z')) {
				i++
			}
			i++
			continue
		}
		if s[i] == '\r' {
			i++
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
