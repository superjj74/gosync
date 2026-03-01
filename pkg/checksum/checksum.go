package checksum

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FileInfo contiene le informazioni di un file
type FileInfo struct {
	Path     string      `json:"path"`
	Size     int64       `json:"size"`
	ModTime  time.Time   `json:"mod_time"`
	Mode     os.FileMode `json:"mode"`
	IsDir    bool        `json:"is_dir"`
	Checksum string      `json:"checksum,omitempty"`
}

// ScanResult contiene il risultato della scansione
type ScanResult struct {
	Files   map[string]FileInfo `json:"files"`
	BaseDir string              `json:"base_dir"`
}

// ExcludeRules gestisce le regole di esclusione
type ExcludeRules struct {
	Patterns []string
}

// NewExcludeRules crea nuove regole di esclusione
func NewExcludeRules(patterns []string) *ExcludeRules {
	return &ExcludeRules{Patterns: patterns}
}

// ShouldExclude verifica se un path deve essere escluso
func (e *ExcludeRules) ShouldExclude(relPath string) bool {
	for _, pattern := range e.Patterns {
		// Match esatto o prefisso directory
		if relPath == pattern || strings.HasPrefix(relPath, pattern+"/") {
			return true
		}
		// Match con filepath.Match per glob patterns
		if matched, _ := filepath.Match(pattern, filepath.Base(relPath)); matched {
			return true
		}
		// Match su qualsiasi componente del path
		parts := strings.Split(relPath, "/")
		for _, part := range parts {
			if part == pattern {
				return true
			}
			if matched, _ := filepath.Match(pattern, part); matched {
				return true
			}
		}
	}
	return false
}

// ScanLocal scansiona una directory locale
func ScanLocal(baseDir string, excludes *ExcludeRules, withChecksum bool) (*ScanResult, error) {
	result := &ScanResult{
		Files:   make(map[string]FileInfo),
		BaseDir: baseDir,
	}

	err := filepath.Walk(baseDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errori di permessi
		}

		relPath, err := filepath.Rel(baseDir, path)
		if err != nil {
			return nil
		}

		// Normalizza separatori a /
		relPath = filepath.ToSlash(relPath)

		if relPath == "." {
			return nil
		}

		// Controlla esclusioni
		if excludes != nil && excludes.ShouldExclude(relPath) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		fi := FileInfo{
			Path:    relPath,
			Size:    info.Size(),
			ModTime: info.ModTime(),
			Mode:    info.Mode(),
			IsDir:   info.IsDir(),
		}

		// Calcola checksum per i file (non directory)
		if withChecksum && !info.IsDir() && info.Size() > 0 {
			if cs, err := FileChecksum(path); err == nil {
				fi.Checksum = cs
			}
		}

		result.Files[relPath] = fi
		return nil
	})

	return result, err
}

// FileChecksum calcola l'MD5 di un file
func FileChecksum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// GenerateRemoteScanScript genera uno script bash che scansiona i file remoti
// Restituisce: path\tsize\tmod_epoch\tmode\tchecksum per ogni file
func GenerateRemoteScanScript(baseDir string, excludes *ExcludeRules, withChecksum bool) string {
	var sb strings.Builder

	// Build find exclude args
	sb.WriteString(fmt.Sprintf("cd %s 2>/dev/null || exit 1\n", baseDir))

	// Costruisci le esclusioni per find
	excludeArgs := ""
	if excludes != nil && len(excludes.Patterns) > 0 {
		parts := []string{}
		for _, p := range excludes.Patterns {
			parts = append(parts, fmt.Sprintf("-name '%s' -prune", p))
		}
		excludeArgs = "\\( " + strings.Join(parts, " -o ") + " \\) -o"
	}

	if withChecksum {
		// Con checksum MD5
		sb.WriteString(fmt.Sprintf(
			"find . %s -print0 | while IFS= read -r -d '' f; do\n"+
				"  if [ -d \"$f\" ]; then\n"+
				"    stat -c '%%n\\t%%s\\t%%Y\\t%%a\\tDIR' \"$f\" 2>/dev/null\n"+
				"  elif [ -f \"$f\" ]; then\n"+
				"    CS=$(md5sum \"$f\" 2>/dev/null | cut -d' ' -f1)\n"+
				"    stat -c '%%n\\t%%s\\t%%Y\\t%%a' \"$f\" 2>/dev/null | tr '\\n' '\\t'\n"+
				"    echo \"$CS\"\n"+
				"  fi\n"+
				"done\n",
			excludeArgs,
		))
	} else {
		// Senza checksum (più veloce)
		sb.WriteString(fmt.Sprintf(
			"find . %s -print0 | while IFS= read -r -d '' f; do\n"+
				"  if [ -d \"$f\" ]; then\n"+
				"    stat -c '%%n\\t%%s\\t%%Y\\t%%a\\tDIR' \"$f\" 2>/dev/null\n"+
				"  elif [ -f \"$f\" ]; then\n"+
				"    stat -c '%%n\\t%%s\\t%%Y\\t%%a\\t-' \"$f\" 2>/dev/null\n"+
				"  fi\n"+
				"done\n",
			excludeArgs,
		))
	}

	return sb.String()
}

// ParseRemoteScan parsa l'output dello script di scansione remota
func ParseRemoteScan(output string, baseDir string) *ScanResult {
	result := &ScanResult{
		Files:   make(map[string]FileInfo),
		BaseDir: baseDir,
	}

	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, "\t")
		if len(parts) < 5 {
			continue
		}

		relPath := parts[0]
		// Rimuovi prefisso "./"
		relPath = strings.TrimPrefix(relPath, "./")
		if relPath == "" || relPath == "." {
			continue
		}

		var size int64
		fmt.Sscanf(parts[1], "%d", &size)

		var modEpoch int64
		fmt.Sscanf(parts[2], "%d", &modEpoch)

		var modeInt uint32
		fmt.Sscanf(parts[3], "%o", &modeInt)

		isDir := parts[4] == "DIR"
		checksum := ""
		if !isDir && parts[4] != "-" {
			checksum = parts[4]
		}

		result.Files[relPath] = FileInfo{
			Path:     relPath,
			Size:     size,
			ModTime:  time.Unix(modEpoch, 0),
			Mode:     os.FileMode(modeInt),
			IsDir:    isDir,
			Checksum: checksum,
		}
	}

	return result
}
