// Command route-sync applies only the bundled account listener configuration
// over an existing, pinned panel SSH connection. It never accepts remote shell input.
package main

import (
	"bytes"
	"database/sql"
	_ "embed"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"v/internal/node"
)

//go:embed node.py
var installer string

//go:embed network.py
var network string

func main() {
	if err := apply(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func apply() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("expected node ID")
	}
	id, err := strconv.ParseInt(os.Args[1], 10, 64)
	if err != nil || id <= 0 {
		return fmt.Errorf("invalid node ID")
	}
	const base = "/var/lib/docker/volumes/v-panel-"
	db, err := sql.Open("sqlite", "file:"+base+"data/_data/v.db?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var host, user, enc string
	var port int
	if err = db.QueryRow("select ssh_host,ssh_port,ssh_user,ssh_password from nodes where id=? and status='online'", id).Scan(&host, &port, &user, &enc); err != nil {
		return err
	}
	cb, err := knownhosts.New(base + "config/_data/ssh_known_hosts")
	if err != nil {
		return err
	}
	// Use the existing panel key in memory only.
	secret, err := exec.Command("docker", "exec", "vpanel-v-panel-1", "printenv", "V_JWT_SECRET").Output()
	if err != nil {
		return err
	}
	if err = os.Setenv("V_JWT_SECRET", strings.TrimSpace(string(secret))); err != nil {
		return err
	}
	password, err := node.DecryptSSHPassword(enc)
	os.Unsetenv("V_JWT_SECRET")
	if err != nil {
		return err
	}
	c, err := ssh.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)), &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.Password(password)}, HostKeyCallback: cb, Timeout: 10 * time.Second})
	if err != nil {
		return err
	}
	defer c.Close()
	session, err := c.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 8<<20))
	if err != nil {
		return err
	}
	session.Stdin = bytes.NewReader(data)
	session.Stderr = os.Stderr
	script := fmt.Sprintf("NETWORK_SOURCE=%q\n", network) + network + installer
	return session.Run("python3 -c '" + strings.ReplaceAll(script, "'", "'\\''") + "'")
}
