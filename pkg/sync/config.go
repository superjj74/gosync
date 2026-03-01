package sync

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	sshpkg "gosync/pkg/ssh"
)

// ServerConfig configurazione di un server
type ServerConfig struct {
	Host       string `json:"host"`
	User       string `json:"user"`
	Port       int    `json:"port"`
	Password   string `json:"password,omitempty"`
	KeyFile    string `json:"key_file,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
	Path       string `json:"path"`
}

// Config configurazione globale
type Config struct {
	Servers  map[string]ServerConfig `json:"servers"`
	Defaults struct {
		Exclude  []string `json:"exclude"`
		Compress bool     `json:"compress"`
		Checksum bool     `json:"checksum"`
	} `json:"defaults"`
}

// DefaultConfig restituisce la configurazione di default (senza server)
func DefaultConfig() *Config {
	return &Config{
		Servers: map[string]ServerConfig{},
		Defaults: struct {
			Exclude  []string `json:"exclude"`
			Compress bool     `json:"compress"`
			Checksum bool     `json:"checksum"`
		}{
			Exclude:  []string{".git", "vendor", "node_modules", ".env", "storage/logs", "storage/framework/cache", "storage/framework/sessions", "storage/framework/views"},
			Compress: true,
			Checksum: false,
		},
	}
}

// ConfigPath restituisce il path del file di configurazione
func ConfigPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), "gosync", "config.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "gosync", "config.json")
}

// LoadConfig carica la configurazione dal file, o restituisce il default se non esiste
func LoadConfig() (*Config, error) {
	path := ConfigPath()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("errore parsing config %s: %w", path, err)
	}

	if cfg.Servers == nil {
		cfg.Servers = map[string]ServerConfig{}
	}

	return &cfg, nil
}

// SaveConfig salva la configurazione
func SaveConfig(cfg *Config) error {
	path := ConfigPath()
	os.MkdirAll(filepath.Dir(path), 0700)

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}

// PromptServerConfig chiede i dati di un server interattivamente da stdin
func PromptServerConfig(name string) ServerConfig {
	reader := bufio.NewReader(os.Stdin)

	fmt.Printf("\nConfigurazione server '%s':\n\n", name)

	fmt.Print("  Host: ")
	host, _ := reader.ReadString('\n')
	host = strings.TrimSpace(host)

	fmt.Print("  Utente: ")
	user, _ := reader.ReadString('\n')
	user = strings.TrimSpace(user)

	fmt.Print("  Porta [22]: ")
	portStr, _ := reader.ReadString('\n')
	portStr = strings.TrimSpace(portStr)
	port := 22
	if portStr != "" {
		if p, err := strconv.Atoi(portStr); err == nil {
			port = p
		}
	}

	fmt.Print("  Chiave SSH (path, vuoto per password): ")
	keyFile, _ := reader.ReadString('\n')
	keyFile = strings.TrimSpace(keyFile)

	var password, passphrase string
	if keyFile == "" {
		fmt.Print("  Password: ")
		password, _ = reader.ReadString('\n')
		password = strings.TrimSpace(password)
	} else {
		fmt.Print("  Passphrase chiave (vuoto se nessuna): ")
		passphrase, _ = reader.ReadString('\n')
		passphrase = strings.TrimSpace(passphrase)
	}

	fmt.Print("  Path remoto: ")
	path, _ := reader.ReadString('\n')
	path = strings.TrimSpace(path)

	fmt.Println()

	return ServerConfig{
		Host:       host,
		User:       user,
		Port:       port,
		Password:   password,
		KeyFile:    keyFile,
		Passphrase: passphrase,
		Path:       path,
	}
}

// EnsureServer verifica che il server esista nella config, altrimenti lo chiede interattivamente
func EnsureServer(cfg *Config, serverName string) error {
	if _, ok := cfg.Servers[serverName]; ok {
		return nil
	}

	srv := PromptServerConfig(serverName)
	cfg.Servers[serverName] = srv

	return SaveConfig(cfg)
}

// GetSSHConfig restituisce la configurazione SSH per un server
func (c *Config) GetSSHConfig(serverName string) (sshpkg.Config, string, error) {
	srv, ok := c.Servers[serverName]
	if !ok {
		available := make([]string, 0, len(c.Servers))
		for k := range c.Servers {
			available = append(available, k)
		}
		return sshpkg.Config{}, "", fmt.Errorf("server '%s' non trovato. Disponibili: %v", serverName, available)
	}

	return sshpkg.Config{
		Host:       srv.Host,
		Port:       srv.Port,
		User:       srv.User,
		Password:   srv.Password,
		KeyFile:    srv.KeyFile,
		Passphrase: srv.Passphrase,
	}, srv.Path, nil
}
