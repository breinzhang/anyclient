package mysqlsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/ssh"

	"github.com/brein/awstool/internal/profile"
)

var (
	sshDialerMu sync.Mutex
	sshDialers  = map[string]bool{}
)

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func buildSSHClientConfig(c profile.MySQLConn) (*ssh.ClientConfig, error) {
	if c.SSHHost == "" || c.SSHUser == "" {
		return nil, errors.New("SSH host and username are required")
	}

	var methods []ssh.AuthMethod
	if keyPath := strings.TrimSpace(c.SSHPrivateKeyPath); keyPath != "" {
		keyData, err := os.ReadFile(expandHome(keyPath))
		if err != nil {
			return nil, fmt.Errorf("read SSH private key %q: %w", keyPath, err)
		}
		var signer ssh.Signer
		if c.SSHPassphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyData, []byte(c.SSHPassphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(keyData)
		}
		if err != nil {
			return nil, fmt.Errorf("parse SSH private key: %w", err)
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	if c.SSHPassword != "" {
		methods = append(methods, ssh.Password(c.SSHPassword))
	}
	if len(methods) == 0 {
		return nil, errors.New("SSH password or private key path is required")
	}

	return &ssh.ClientConfig{
		User:            c.SSHUser,
		Auth:            methods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // Desktop DB client bastion connections match standard GUI client behavior.
		Timeout:         10 * time.Second,
	}, nil
}

// registerSSHDialer registers a go-sql-driver/mysql custom dialer that opens
// each MySQL TCP connection through the configured SSH bastion host.
func registerSSHDialer(c profile.MySQLConn) (string, error) {
	sshCfg, err := buildSSHClientConfig(c)
	if err != nil {
		return "", err
	}
	sshPort := c.SSHPort
	if sshPort <= 0 {
		sshPort = 22
	}
	sshAddr := net.JoinHostPort(c.SSHHost, strconv.Itoa(sshPort))

	keyBytes, _ := json.Marshal(struct {
		Host       string
		Port       int
		User       string
		Password   string
		KeyPath    string
		Passphrase string
	}{c.SSHHost, sshPort, c.SSHUser, c.SSHPassword, c.SSHPrivateKeyPath, c.SSHPassphrase})
	sum := sha256.Sum256(keyBytes)
	netName := "anyclient-ssh-" + hex.EncodeToString(sum[:8])

	sshDialerMu.Lock()
	defer sshDialerMu.Unlock()
	if !sshDialers[netName] {
		mysql.RegisterDialContext(netName, func(ctx context.Context, targetAddr string) (net.Conn, error) {
			d := net.Dialer{Timeout: 10 * time.Second}
			rawConn, err := d.DialContext(ctx, "tcp", sshAddr)
			if err != nil {
				return nil, fmt.Errorf("dial SSH bastion %s: %w", sshAddr, err)
			}
			if deadline, ok := ctx.Deadline(); ok {
				_ = rawConn.SetDeadline(deadline)
			}
			cConn, chans, reqs, err := ssh.NewClientConn(rawConn, sshAddr, sshCfg)
			if err != nil {
				_ = rawConn.Close()
				return nil, fmt.Errorf("SSH handshake with %s: %w", sshAddr, err)
			}
			client := ssh.NewClient(cConn, chans, reqs)
			tunConn, err := client.Dial("tcp", targetAddr)
			if err != nil {
				_ = client.Close()
				return nil, fmt.Errorf("SSH tunnel dial %s: %w", targetAddr, err)
			}
			_ = rawConn.SetDeadline(time.Time{})
			return &sshTunneledConn{Conn: tunConn, transport: rawConn, client: client}, nil
		})
		sshDialers[netName] = true
	}
	return netName, nil
}

type sshTunneledConn struct {
	net.Conn
	transport net.Conn
	client    *ssh.Client
}

// Each tunnel owns one TCP transport. SSH channels themselves reject deadlines.
func (s *sshTunneledConn) SetDeadline(t time.Time) error {
	return s.transport.SetDeadline(t)
}

func (s *sshTunneledConn) SetReadDeadline(t time.Time) error {
	return s.transport.SetReadDeadline(t)
}

func (s *sshTunneledConn) SetWriteDeadline(t time.Time) error {
	return s.transport.SetWriteDeadline(t)
}

func (s *sshTunneledConn) Close() error {
	err1 := s.Conn.Close()
	err2 := s.client.Close()
	if err1 != nil {
		return err1
	}
	return err2
}
