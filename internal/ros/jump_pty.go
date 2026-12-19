package ros

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Matches RouterOS prompts like: `[admin@Branch-hEX] > ` or `[admin@Core] /ip> `
var rosPromptRe = regexp.MustCompile(`\[([^@\]]+)@([^\]]+)\](?:\s+[^>\r\n]*)?\s*>\s*$`)

// JumpPTYClient executes RouterOS commands over an interactive `/system ssh` session
// opened through a parent MikroTik router. Used as an automatic fallback when
// `direct-tcpip` SSH port forwarding is disabled on the parent router.
type JumpPTYClient struct {
	mu       sync.Mutex
	session  *ssh.Session
	stdin    io.WriteCloser
	outCh    chan []byte
	errCh    chan error
	buf      bytes.Buffer
	cfg      ConnectConfig
	identity string
	hops     []string
	closed   bool
}

func dialJumpInteractive(parent *ssh.Client, parentHops []string, cfg ConnectConfig) (Client, error) {
	if parent == nil {
		return nil, fmt.Errorf("parent SSH connection is closed")
	}

	session, err := parent.NewSession()
	if err != nil {
		return nil, fmt.Errorf("new jump session: %w", err)
	}

	modes := ssh.TerminalModes{
		ssh.ECHO:          0,
		ssh.TTY_OP_ISPEED: 115200,
		ssh.TTY_OP_OSPEED: 115200,
	}
	if err := session.RequestPty("vt100", 40, 220, modes); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("request pty for /system ssh: %w", err)
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("jump stdin pipe: %w", err)
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("jump stdout pipe: %w", err)
	}

	if err := session.Shell(); err != nil {
		_ = session.Close()
		return nil, fmt.Errorf("start shell on parent router: %w", err)
	}

	jp := &JumpPTYClient{
		session:  session,
		stdin:    stdin,
		outCh:    make(chan []byte, 64),
		errCh:    make(chan error, 1),
		cfg:      cfg,
		identity: strings.TrimSpace(cfg.Host),
		hops:     append(append([]string{}, parentHops...), strings.TrimSpace(cfg.Host)),
	}

	go func() {
		tmp := make([]byte, 4096)
		for {
			n, rerr := stdout.Read(tmp)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, tmp[:n])
				jp.outCh <- cp
			}
			if rerr != nil {
				jp.errCh <- rerr
				return
			}
		}
	}()

	// Wait briefly for initial parent RouterOS prompt
	_, _ = jp.readUntil(func(s string) bool {
		return rosPromptRe.MatchString(s)
	}, 6*time.Second)

	user := strings.TrimSpace(cfg.User)
	if user == "" {
		user = "admin"
	}
	port := strings.TrimSpace(cfg.Port)
	if port == "" {
		port = "22"
	}
	jumpCmd := fmt.Sprintf("/system ssh address=%s port=%s user=%s\r\n", strings.TrimSpace(cfg.Host), port, user)
	if _, err := stdin.Write([]byte(jumpCmd)); err != nil {
		_ = jp.Close()
		return nil, fmt.Errorf("send /system ssh command: %w", err)
	}

	if err := jp.completeHandshake(cfg.Password); err != nil {
		_ = jp.Close()
		return nil, err
	}

	// Best-effort identity fetch
	if out, err := jp.Run("/system identity print"); err == nil {
		if id := parseIdentity(out); id != "" {
			jp.SetIdentity(id)
		}
	}

	return jp, nil
}

func (j *JumpPTYClient) completeHandshake(password string) error {
	deadline := time.Now().Add(15 * time.Second)
	sentPass := false
	sentYes := false
	var acc strings.Builder

	for time.Now().Before(deadline) {
		remaining := time.Until(deadline)
		if remaining > 400*time.Millisecond {
			remaining = 400 * time.Millisecond
		}
		select {
		case chunk := <-j.outCh:
			acc.WriteString(stripANSI(string(chunk)))
			cur := acc.String()
			lower := strings.ToLower(cur)

			if strings.Contains(lower, "connection refused") ||
				strings.Contains(lower, "timeout") ||
				strings.Contains(lower, "no route to host") ||
				strings.Contains(lower, "failure:") ||
				strings.Contains(lower, "permission denied") ||
				strings.Contains(lower, "authentication failed") {
				return fmt.Errorf("interactive /system ssh failed: %s", strings.TrimSpace(lastNonEmptyLine(cur)))
			}

			if !sentYes && (strings.Contains(lower, "(yes/no)") || strings.Contains(lower, "continue connecting")) {
				_, _ = j.stdin.Write([]byte("yes\r\n"))
				sentYes = true
				acc.Reset()
				continue
			}

			if !sentPass && strings.Contains(lower, "password:") {
				_, _ = j.stdin.Write([]byte(password + "\r\n"))
				sentPass = true
				acc.Reset()
				continue
			}

			if sentPass {
				if m := rosPromptRe.FindStringSubmatch(strings.TrimRight(cur, " ")); m != nil {
					if m[2] != "" {
						j.SetIdentity(m[2])
					}
					return nil
				}
			}
			// Key-based login without password prompt
			if !sentPass && time.Since(deadline.Add(-15*time.Second)) > 1500*time.Millisecond {
				if m := rosPromptRe.FindStringSubmatch(strings.TrimRight(cur, " ")); m != nil {
					if m[2] != "" {
						j.SetIdentity(m[2])
					}
					return nil
				}
			}

		case err := <-j.errCh:
			return fmt.Errorf("jump shell closed: %w", err)
		case <-time.After(remaining):
		}
	}
	return fmt.Errorf("timed out waiting for remote MikroTik prompt via /system ssh")
}

func (j *JumpPTYClient) readUntil(done func(string) bool, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	j.buf.Reset()
	for time.Now().Before(deadline) {
		remaining := time.Until(deadline)
		if remaining > 250*time.Millisecond {
			remaining = 250 * time.Millisecond
		}
		select {
		case chunk := <-j.outCh:
			j.buf.Write(chunk)
			clean := stripANSI(j.buf.String())
			if done(clean) {
				return clean, nil
			}
		case err := <-j.errCh:
			return stripANSI(j.buf.String()), err
		case <-time.After(remaining):
		}
	}
	return stripANSI(j.buf.String()), fmt.Errorf("command timed out")
}

func (j *JumpPTYClient) drain() {
	for {
		select {
		case <-j.outCh:
		default:
			return
		}
	}
}

func (j *JumpPTYClient) Run(cmd string) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.closed {
		return "", fmt.Errorf("connection closed")
	}

	j.drain()
	if _, err := j.stdin.Write([]byte(cmd + "\r\n")); err != nil {
		return "", fmt.Errorf("send command: %w", err)
	}

	raw, err := j.readUntil(func(s string) bool {
		lines := strings.Split(s, "\n")
		if len(lines) == 0 {
			return false
		}
		last := lines[len(lines)-1]
		return rosPromptRe.MatchString(last)
	}, 15*time.Second)

	cleaned := cleanPTYOutput(raw, cmd)
	if err != nil && strings.TrimSpace(cleaned) == "" {
		return "", err
	}
	return cleaned, nil
}

// DialJump opens another hop on top of the current interactive SSH session?
// To avoid corrupting the active router's PTY, we tell the user clearly when nested beyond a non-forwarding hop.
func (j *JumpPTYClient) DialJump(cfg ConnectConfig) (Client, error) {
	if cfg.Demo {
		return NewDemoClient(cfg, j.HopChain()), nil
	}
	return nil, fmt.Errorf("cannot open a parallel window from a fallback /system ssh hop; enable `/ip ssh set forwarding-enabled=both` on the parent router for multi-hop tunneling")
}

func (j *JumpPTYClient) Host() string { return j.cfg.Host }
func (j *JumpPTYClient) Port() string {
	if strings.TrimSpace(j.cfg.Port) == "" {
		return "22"
	}
	return j.cfg.Port
}
func (j *JumpPTYClient) User() string {
	if strings.TrimSpace(j.cfg.User) == "" {
		return "admin"
	}
	return j.cfg.User
}
func (j *JumpPTYClient) Identity() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.identity
}
func (j *JumpPTYClient) SetIdentity(name string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.identity = name
	if len(j.hops) > 0 {
		j.hops[len(j.hops)-1] = name
	}
}
func (j *JumpPTYClient) HopChain() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	cp := make([]string, len(j.hops))
	copy(cp, j.hops)
	return cp
}
func (j *JumpPTYClient) IsDemo() bool { return false }

func (j *JumpPTYClient) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return nil
	}
	j.closed = true
	_, _ = j.stdin.Write([]byte("/quit\r\n"))
	_ = j.stdin.Close()
	return j.session.Close()
}

// cleanPTYOutput strips echoed command lines and the trailing RouterOS prompt.
func cleanPTYOutput(raw, cmd string) string {
	lines := strings.Split(raw, "\n")
	if len(lines) > 0 && rosPromptRe.MatchString(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	// Drop echoed command if present at top
	trimmedCmd := strings.TrimSpace(cmd)
	if len(lines) > 0 && trimmedCmd != "" && strings.Contains(lines[0], trimmedCmd) {
		lines = lines[1:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func lastNonEmptyLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return s
}
