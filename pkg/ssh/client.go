package ssh

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Config contiene la configurazione SSH
type Config struct {
	Host       string
	Port       int
	User       string
	Password   string
	KeyFile    string
	Passphrase string
	Timeout    time.Duration
}

// Client è il client SSH che usa il binario ssh di sistema
type Client struct {
	config    Config
	connected bool
}

// NewClient crea un nuovo client SSH
func NewClient(cfg Config) *Client {
	if cfg.Port == 0 {
		cfg.Port = 22
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}
	return &Client{config: cfg}
}

// Connect testa la connessione SSH
func (c *Client) Connect() error {
	out, err := c.Run("echo __GOSYNC_OK__")
	if err != nil {
		return fmt.Errorf("connessione SSH fallita a %s@%s:%d: %w", c.config.User, c.config.Host, c.config.Port, err)
	}
	if !strings.Contains(out, "__GOSYNC_OK__") {
		return fmt.Errorf("risposta inattesa dal server")
	}
	c.connected = true
	return nil
}

// sshArgs restituisce gli argomenti base per ssh
func (c *Client) sshArgs() []string {
	args := []string{
		"-o", "StrictHostKeyChecking=no",
		"-o", "BatchMode=yes",
		"-o", fmt.Sprintf("ConnectTimeout=%d", int(c.config.Timeout.Seconds())),
		"-p", fmt.Sprintf("%d", c.config.Port),
	}
	if c.config.KeyFile != "" {
		args = append(args, "-i", c.config.KeyFile)
	}
	return args
}

// wrapCmd avvolge un comando con sshpass se necessario
func (c *Client) wrapCmd(name string, args []string) *exec.Cmd {
	if c.config.Password != "" {
		if _, err := exec.LookPath("sshpass"); err == nil {
			sshpassArgs := []string{"-p", c.config.Password, name}
			sshpassArgs = append(sshpassArgs, args...)
			cmd := exec.Command("sshpass", sshpassArgs...)
			return cmd
		}
	}
	cmd := exec.Command(name, args...)
	return cmd
}

// Run esegue un comando remoto e restituisce l'output
func (c *Client) Run(cmdStr string) (string, error) {
	args := c.sshArgs()
	args = append(args, fmt.Sprintf("%s@%s", c.config.User, c.config.Host))
	args = append(args, cmdStr)

	cmd := c.wrapCmd("ssh", args)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	output := strings.TrimSpace(stdout.String())

	if err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return output, fmt.Errorf("%s: %s", err, errMsg)
		}
		return output, err
	}

	return output, nil
}

// RunStream esegue un comando e restituisce stdout come reader
func (c *Client) RunStream(cmdStr string) (io.ReadCloser, *exec.Cmd, error) {
	args := c.sshArgs()
	args = append(args, fmt.Sprintf("%s@%s", c.config.User, c.config.Host))
	args = append(args, cmdStr)

	cmd := c.wrapCmd("ssh", args)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}

	return stdout, cmd, nil
}

// WriteFile scrive un file sul server remoto
func (c *Client) WriteFile(remotePath string, reader io.Reader, size int64, mode os.FileMode) error {
	dir := filepath.Dir(remotePath)
	c.Run(fmt.Sprintf("mkdir -p '%s'", dir))

	args := c.sshArgs()
	args = append(args, fmt.Sprintf("%s@%s", c.config.User, c.config.Host))
	args = append(args, fmt.Sprintf("cat > '%s' && chmod %04o '%s'", remotePath, mode, remotePath))

	cmd := c.wrapCmd("ssh", args)
	cmd.Stdin = reader

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("write %s: %s", remotePath, stderr.String())
	}
	return nil
}

// ReadFile legge un file dal server remoto
func (c *Client) ReadFile(remotePath string) (io.ReadCloser, *exec.Cmd, error) {
	return c.RunStream(fmt.Sprintf("cat '%s'", remotePath))
}

// Close chiude la connessione
func (c *Client) Close() error {
	c.connected = false
	return nil
}

// IsConnected verifica se il client è connesso
func (c *Client) IsConnected() bool {
	return c.connected
}

// CheckSshpass verifica se sshpass è installato
func CheckSshpass() bool {
	_, err := exec.LookPath("sshpass")
	return err == nil
}
