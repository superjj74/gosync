package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	sshpkg "gosync/pkg/ssh"
	gosync "gosync/pkg/sync"
	"gosync/pkg/ui"
)

var version = "1.0.0"

func main() {
	// Subcommands
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "pull":
		runSync(gosync.Pull, os.Args[2:])
	case "push":
		runSync(gosync.Push, os.Args[2:])
	case "add":
		runAdd(os.Args[2:])
	case "config":
		runConfig(os.Args[2:])
	case "list":
		runList()
	case "version":
		fmt.Printf("gosync v%s\n", version)
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Comando sconosciuto: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Printf(`
%s - Sync file via SSH (cross-platform rsync alternativo)

%s:
  gosync pull <server>[:<path>] [<local_path>] [opzioni]
  gosync push <server>[:<path>] [<local_path>] [opzioni]
  gosync add <server>                  Aggiunge un server alla configurazione
  gosync list                          Mostra server configurati
  gosync config                        Mostra/genera configurazione
  gosync version                       Versione

%s:
  gosync pull prod                     Pull da produzione (usa path da config)
  gosync push stage                    Push verso stage
  gosync pull prod:/var/www/app ./app  Pull con path espliciti
  gosync pull prod --dry-run           Mostra cosa farebbe senza modificare
  gosync push stage --delete           Push e cancella file extra su stage
  gosync pull prod --checksum          Confronta via MD5 (più lento, più preciso)
  gosync pull prod --exclude .git,vendor,node_modules

%s:
  --dry-run       Mostra cosa farebbe senza modificare
  --delete        Elimina file nella destinazione non presenti nella sorgente
  --checksum      Usa MD5 per confrontare (più lento ma preciso)
  --compress      Comprimi durante il trasferimento (default: true)
  --exclude       Lista esclusioni separate da virgola
  --verbose       Output dettagliato
  --no-config     Non usare il file di configurazione

%s: %s

`,
		ui.Bold+"gosync v"+version+ui.Reset,
		ui.Bold+"Uso"+ui.Reset,
		ui.Bold+"Esempi"+ui.Reset,
		ui.Bold+"Opzioni"+ui.Reset,
		ui.Bold+"Config"+ui.Reset,
		gosync.ConfigPath(),
	)
}

func runSync(action gosync.Action, args []string) {
	fs := flag.NewFlagSet("sync", flag.ExitOnError)

	dryRun := fs.Bool("dry-run", false, "Mostra cosa farebbe senza modificare")
	delete := fs.Bool("delete", false, "Elimina file extra nella destinazione")
	useChecksum := fs.Bool("checksum", false, "Usa MD5 per confronto")
	compress := fs.Bool("compress", true, "Comprimi durante il trasferimento")
	excludeStr := fs.String("exclude", "", "Esclusioni separate da virgola")
	verbose := fs.Bool("verbose", false, "Output dettagliato")
	noConfig := fs.Bool("no-config", false, "Non usare file di configurazione")

	// SSH direct flags
	host := fs.String("host", "", "Host SSH (override config)")
	user := fs.String("user", "", "Utente SSH (override config)")
	port := fs.Int("port", 0, "Porta SSH (override config)")
	password := fs.String("password", "", "Password SSH (override config)")
	keyFile := fs.String("key", "", "Chiave SSH (override config)")
	passphrase := fs.String("passphrase", "", "Passphrase chiave SSH")

	fs.Parse(args)

	if fs.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "Errore: specificare il server\n")
		printUsage()
		os.Exit(1)
	}

	// Parse server[:path]
	serverArg := fs.Arg(0)
	localPath := fs.Arg(1)

	serverName, remotePath := parseServerArg(serverArg)

	// Carica configurazione
	var sshConfig sshpkg.Config
	var configPath string
	var exclude []string

	if !*noConfig {
		cfg, err := gosync.LoadConfig()
		if err == nil {
			// Se il server non esiste e non ci sono flag SSH diretti, chiedi interattivamente
			if _, _, err := cfg.GetSSHConfig(serverName); err != nil && *host == "" {
				fmt.Printf("Server '%s' non configurato.\n", serverName)
				if err := gosync.EnsureServer(cfg, serverName); err != nil {
					ui.Err("Errore salvataggio config: " + err.Error())
					os.Exit(1)
				}
				fmt.Printf("Server '%s' salvato in %s\n", serverName, gosync.ConfigPath())
			}

			sshCfg, cfgPath, err := cfg.GetSSHConfig(serverName)
			if err == nil {
				sshConfig = sshCfg
				configPath = cfgPath
				exclude = cfg.Defaults.Exclude
				if !*compress {
					*compress = cfg.Defaults.Compress
				}
				if !*useChecksum {
					*useChecksum = cfg.Defaults.Checksum
				}
			}
		}
	}

	// Override da flags
	if *host != "" {
		sshConfig.Host = *host
	}
	if *user != "" {
		sshConfig.User = *user
	}
	if *port != 0 {
		sshConfig.Port = *port
	}
	if *password != "" {
		sshConfig.Password = *password
	}
	if *keyFile != "" {
		sshConfig.KeyFile = *keyFile
	}
	if *passphrase != "" {
		sshConfig.Passphrase = *passphrase
	}

	// Validazione
	if sshConfig.Host == "" {
		fmt.Fprintf(os.Stderr, "Errore: server '%s' non trovato e --host non specificato\n", serverName)
		os.Exit(1)
	}

	// Path
	if remotePath == "" {
		remotePath = configPath
	}
	if remotePath == "" {
		fmt.Fprintf(os.Stderr, "Errore: specificare il path remoto (server:/path o nella config)\n")
		os.Exit(1)
	}

	if localPath == "" {
		localPath = "."
	}

	// Esclusioni
	if *excludeStr != "" {
		exclude = strings.Split(*excludeStr, ",")
		for i := range exclude {
			exclude[i] = strings.TrimSpace(exclude[i])
		}
	}

	// Esegui
	engine := gosync.NewEngine(gosync.Options{
		Action:     action,
		LocalPath:  localPath,
		RemotePath: remotePath,
		SSHConfig:  sshConfig,
		Exclude:    exclude,
		Delete:     *delete,
		DryRun:     *dryRun,
		Checksum:   *useChecksum,
		Compress:   *compress,
		Verbose:    *verbose,
	})

	if err := engine.Run(); err != nil {
		ui.Err(err.Error())
		os.Exit(1)
	}
}

func runAdd(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Errore: specificare il nome del server\n")
		fmt.Fprintf(os.Stderr, "Uso: gosync add <nome-server>\n")
		os.Exit(1)
	}

	serverName := args[0]

	cfg, err := gosync.LoadConfig()
	if err != nil {
		ui.Err("Errore caricamento config: " + err.Error())
		os.Exit(1)
	}

	if _, ok := cfg.Servers[serverName]; ok {
		fmt.Fprintf(os.Stderr, "Errore: server '%s' già configurato\n", serverName)
		os.Exit(1)
	}

	if err := gosync.EnsureServer(cfg, serverName); err != nil {
		ui.Err("Errore salvataggio config: " + err.Error())
		os.Exit(1)
	}

	ui.Ok(fmt.Sprintf("Server '%s' salvato in %s", serverName, gosync.ConfigPath()))
}

func runConfig(args []string) {
	cfg, err := gosync.LoadConfig()
	if err != nil {
		ui.Err("Errore caricamento config: " + err.Error())
		os.Exit(1)
	}

	fmt.Printf("Config: %s\n\n", gosync.ConfigPath())

	for name, srv := range cfg.Servers {
		passDisplay := "****"
		if srv.Password == "" {
			passDisplay = "(chiave SSH)"
		}
		fmt.Printf("  %s:\n", name)
		fmt.Printf("    Host:     %s:%d\n", srv.Host, srv.Port)
		fmt.Printf("    User:     %s\n", srv.User)
		fmt.Printf("    Auth:     %s\n", passDisplay)
		fmt.Printf("    Path:     %s\n", srv.Path)
		fmt.Println()
	}

	fmt.Printf("  Exclude: %v\n", cfg.Defaults.Exclude)
	fmt.Printf("  Compress: %v\n", cfg.Defaults.Compress)
	fmt.Printf("  Checksum: %v\n", cfg.Defaults.Checksum)
}

func runList() {
	cfg, err := gosync.LoadConfig()
	if err != nil {
		ui.Err("Errore: " + err.Error())
		os.Exit(1)
	}

	fmt.Println()
	fmt.Println("  Server configurati:")
	fmt.Println()
	for name, srv := range cfg.Servers {
		fmt.Printf("    %s  →  %s@%s:%d%s\n", name, srv.User, srv.Host, srv.Port, srv.Path)
	}
	fmt.Println()
}

func parseServerArg(arg string) (server, path string) {
	parts := strings.SplitN(arg, ":", 2)
	server = parts[0]
	if len(parts) > 1 {
		path = parts[1]
	}
	return
}
