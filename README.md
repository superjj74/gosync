# GoSync

Alternativa cross-platform a `rsync` per sincronizzare file tra macchina locale e server remoti via SSH.

## Caratteristiche

- **Push/Pull** bidirezionale via SSH
- **Rilevamento modifiche** tramite size+mtime oppure checksum MD5
- **Compressione gzip** opzionale per il trasferimento
- **Dry-run** per anteprima delle operazioni
- **Configurazione interattiva** - al primo utilizzo chiede i dati del server e li salva
- **Zero dipendenze esterne** - solo libreria standard Go
- **Cross-platform** - Linux, macOS, Windows

## Installazione

### Da sorgente

```bash
git clone https://github.com/superjj74/gosync.git
cd gosync
make build      # compila per la piattaforma corrente
make install    # installa in /usr/local/bin
```

### Build multi-piattaforma

```bash
make linux      # Linux AMD64
make windows    # Windows AMD64
make darwin     # macOS AMD64 + ARM64
make all        # tutte le piattaforme
```

I binari vengono generati nella cartella `build/`.

## Uso

### Comandi principali

```bash
gosync pull <server>[:<path>] [<local_path>] [opzioni]   # scarica da remoto
gosync push <server>[:<path>] [<local_path>] [opzioni]   # carica su remoto
gosync add <server>                                       # aggiunge un server alla config
gosync list                                               # mostra server configurati
gosync config                                             # mostra configurazione
```

### Esempi

```bash
# Pull da produzione (la prima volta chiede i dati del server)
gosync pull prod

# Push verso staging
gosync push stage

# Pull con path espliciti
gosync pull prod:/var/www/app ./myapp

# Anteprima senza modificare
gosync pull prod --dry-run

# Confronto tramite MD5 (piu lento ma preciso)
gosync pull prod --checksum

# Cancella file extra nella destinazione
gosync push stage --delete

# Esclusioni personalizzate
gosync pull prod --exclude .git,vendor,node_modules

# Aggiungere un server alla configurazione
gosync add production
```

### Opzioni

| Flag | Descrizione |
|------|-------------|
| `--dry-run` | Mostra cosa farebbe senza modificare |
| `--delete` | Elimina file nella destinazione non presenti nella sorgente |
| `--checksum` | Usa MD5 per confrontare (piu lento ma preciso) |
| `--compress` | Comprimi durante il trasferimento (default: true) |
| `--exclude` | Lista esclusioni separate da virgola |
| `--verbose` | Output dettagliato |
| `--no-config` | Non usare il file di configurazione |

E' possibile anche specificare i parametri SSH direttamente:

```bash
gosync pull --host example.com --user ubuntu --port 2222 --key ~/.ssh/id_rsa myserver:/var/www
```

## Configurazione

Al primo utilizzo di un server, GoSync chiede i dati interattivamente e li salva in un file JSON:

- **Linux/macOS:** `~/.config/gosync/config.json`
- **Windows:** `%APPDATA%\gosync\config.json`

Esempio di configurazione:

```json
{
  "servers": {
    "prod": {
      "host": "example.com",
      "user": "deploy",
      "port": 22,
      "password": "...",
      "path": "/var/www/app"
    }
  },
  "defaults": {
    "exclude": [".git", "vendor", "node_modules", ".env"],
    "compress": true,
    "checksum": false
  }
}
```

## Requisiti

- **Go 1.22+** (per compilare)
- **ssh** installato nel sistema
- **sshpass** (opzionale, per autenticazione con password)
- **bash** sul server remoto

## Licenza

MIT
