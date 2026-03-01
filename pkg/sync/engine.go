package sync

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gosync/pkg/checksum"
	sshpkg "gosync/pkg/ssh"
	"gosync/pkg/ui"
)

type Action int

const (
	Pull Action = iota
	Push
)

type Options struct {
	Action     Action
	LocalPath  string
	RemotePath string
	SSHConfig  sshpkg.Config
	Exclude    []string
	Delete     bool
	DryRun     bool
	Checksum   bool
	Compress   bool
	Verbose    bool
}

type Stats struct {
	Transferred int
	Skipped     int
	Deleted     int
	TotalBytes  int64
	StartTime   time.Time
}

type Engine struct {
	opts    Options
	client  *sshpkg.Client
	exclude *checksum.ExcludeRules
	stats   Stats
}

func NewEngine(opts Options) *Engine {
	return &Engine{
		opts:    opts,
		exclude: checksum.NewExcludeRules(opts.Exclude),
		stats:   Stats{StartTime: time.Now()},
	}
}

func (e *Engine) Run() error {
	remote := fmt.Sprintf("%s@%s:%d%s", e.opts.SSHConfig.User, e.opts.SSHConfig.Host, e.opts.SSHConfig.Port, e.opts.RemotePath)
	var source, dest string
	if e.opts.Action == Pull {
		source, dest = remote, e.opts.LocalPath
	} else {
		source, dest = e.opts.LocalPath, remote
	}

	actionStr := "PULL"
	if e.opts.Action == Push {
		actionStr = "PUSH"
	}
	ui.Header(actionStr, source, dest)

	totalSteps := 4

	// Step 1: Connessione
	ui.TaskStart(1, totalSteps, "Connessione SSH")
	if err := e.connect(); err != nil {
		return err
	}
	defer e.client.Close()

	// Step 2: Scansione
	ui.TaskStart(2, totalSteps, "Scansione file")
	localScan, remoteScan, err := e.scan()
	if err != nil {
		return err
	}

	// Step 3: Differenze
	ui.TaskStart(3, totalSteps, "Calcolo differenze")
	toTransfer, toDelete := e.diff(localScan, remoteScan)

	if len(toTransfer) == 0 && len(toDelete) == 0 {
		ui.Ok("Tutto sincronizzato, nessuna modifica necessaria")
		ui.Summary(0, len(localScan.Files), 0, 0, time.Since(e.stats.StartTime))
		return nil
	}

	ui.Ok(fmt.Sprintf("%d da trasferire, %d da eliminare", len(toTransfer), len(toDelete)))

	if e.opts.DryRun {
		paths := make([]string, 0, len(toTransfer))
		for _, f := range toTransfer {
			paths = append(paths, f.Path)
		}
		ui.DryRunSummary(paths, toDelete)
		return nil
	}

	// Step 4: Trasferimento
	ui.TaskStart(4, totalSteps, "Trasferimento file")
	if err := e.transfer(toTransfer, toDelete); err != nil {
		return err
	}

	ui.Summary(e.stats.Transferred, e.stats.Skipped, e.stats.Deleted, e.stats.TotalBytes, time.Since(e.stats.StartTime))
	return nil
}

func (e *Engine) connect() error {
	e.client = sshpkg.NewClient(e.opts.SSHConfig)
	spinner := ui.NewSpinner("Connessione a " + e.opts.SSHConfig.Host)
	spinner.Start()

	if err := e.client.Connect(); err != nil {
		spinner.Stop(false, "Connessione fallita: "+err.Error())
		return err
	}

	spinner.Stop(true, fmt.Sprintf("Connesso a %s:%d", e.opts.SSHConfig.Host, e.opts.SSHConfig.Port))
	return nil
}

func (e *Engine) scan() (*checksum.ScanResult, *checksum.ScanResult, error) {
	spinner := ui.NewSpinner("Scansione file locali")
	spinner.Start()

	if e.opts.Action == Pull {
		os.MkdirAll(e.opts.LocalPath, 0755)
	}

	localScan, err := checksum.ScanLocal(e.opts.LocalPath, e.exclude, e.opts.Checksum)
	if err != nil {
		spinner.Stop(false, "Errore scansione locale")
		return nil, nil, err
	}
	spinner.Stop(true, fmt.Sprintf("Trovati %d file locali", len(localScan.Files)))

	spinner = ui.NewSpinner("Scansione file remoti")
	spinner.Start()

	script := checksum.GenerateRemoteScanScript(e.opts.RemotePath, e.exclude, e.opts.Checksum)
	output, err := e.client.Run(fmt.Sprintf("bash -c '%s'", strings.ReplaceAll(script, "'", "'\\''")))
	if err != nil {
		if e.opts.Action == Push {
			e.client.Run(fmt.Sprintf("mkdir -p %s", e.opts.RemotePath))
			output = ""
		} else {
			spinner.Stop(false, "Directory remota non trovata")
			return nil, nil, fmt.Errorf("directory remota non trovata: %s", e.opts.RemotePath)
		}
	}

	remoteScan := checksum.ParseRemoteScan(output, e.opts.RemotePath)
	spinner.Stop(true, fmt.Sprintf("Trovati %d file remoti", len(remoteScan.Files)))

	return localScan, remoteScan, nil
}

func (e *Engine) diff(localScan, remoteScan *checksum.ScanResult) ([]checksum.FileInfo, []string) {
	var toTransfer []checksum.FileInfo
	var toDelete []string

	var source, dest *checksum.ScanResult
	if e.opts.Action == Pull {
		source, dest = remoteScan, localScan
	} else {
		source, dest = localScan, remoteScan
	}

	for path, srcFile := range source.Files {
		if srcFile.IsDir {
			continue
		}
		dstFile, exists := dest.Files[path]
		if !exists || dstFile.IsDir {
			toTransfer = append(toTransfer, srcFile)
			continue
		}

		needsUpdate := false
		if e.opts.Checksum && srcFile.Checksum != "" && dstFile.Checksum != "" {
			needsUpdate = srcFile.Checksum != dstFile.Checksum
		} else {
			needsUpdate = srcFile.Size != dstFile.Size || srcFile.ModTime.After(dstFile.ModTime)
		}

		if needsUpdate {
			toTransfer = append(toTransfer, srcFile)
		} else {
			e.stats.Skipped++
		}
	}

	if e.opts.Delete {
		for path, dstFile := range dest.Files {
			if dstFile.IsDir {
				continue
			}
			if _, exists := source.Files[path]; !exists {
				toDelete = append(toDelete, path)
			}
		}
	}

	sort.Slice(toTransfer, func(i, j int) bool { return toTransfer[i].Path < toTransfer[j].Path })
	sort.Strings(toDelete)

	return toTransfer, toDelete
}

func (e *Engine) transfer(toTransfer []checksum.FileInfo, toDelete []string) error {
	if e.opts.Action == Pull {
		return e.pullFiles(toTransfer, toDelete)
	}
	return e.pushFiles(toTransfer, toDelete)
}

func (e *Engine) pullFiles(files []checksum.FileInfo, toDelete []string) error {
	totalSize := int64(0)
	for _, f := range files {
		totalSize += f.Size
	}
	bar := ui.NewProgressBar(totalSize, "Download")

	for _, f := range files {
		localPath := filepath.Join(e.opts.LocalPath, filepath.FromSlash(f.Path))
		os.MkdirAll(filepath.Dir(localPath), 0755)
		remotePath := e.opts.RemotePath + "/" + f.Path

		var err error
		if e.opts.Compress && f.Size > 4096 {
			err = e.pullCompressed(remotePath, localPath, f)
			if err != nil {
				err = e.pullRaw(remotePath, localPath, f)
			}
		} else {
			err = e.pullRaw(remotePath, localPath, f)
		}

		if err != nil {
			if e.opts.Verbose {
				ui.Warn(fmt.Sprintf("Skip %s: %v", f.Path, err))
			}
			continue
		}

		e.stats.Transferred++
		e.stats.TotalBytes += f.Size
		bar.Add(f.Size)
	}
	bar.Finish()

	if len(toDelete) > 0 {
		for _, path := range toDelete {
			os.Remove(filepath.Join(e.opts.LocalPath, filepath.FromSlash(path)))
			e.stats.Deleted++
		}
		ui.Ok(fmt.Sprintf("Eliminati %d file locali", len(toDelete)))
	}
	return nil
}

func (e *Engine) pullRaw(remotePath, localPath string, fi checksum.FileInfo) error {
	reader, cmd, err := e.client.ReadFile(remotePath)
	if err != nil {
		return err
	}

	outFile, err := os.OpenFile(localPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode)
	if err != nil {
		cmd.Process.Kill()
		return err
	}

	_, err = io.Copy(outFile, reader)
	outFile.Close()
	cmd.Wait()

	if err != nil {
		return err
	}

	os.Chtimes(localPath, fi.ModTime, fi.ModTime)
	return nil
}

func (e *Engine) pullCompressed(remotePath, localPath string, fi checksum.FileInfo) error {
	reader, cmd, err := e.client.RunStream(fmt.Sprintf("gzip -c '%s'", remotePath))
	if err != nil {
		return err
	}

	gz, err := gzip.NewReader(reader)
	if err != nil {
		cmd.Process.Kill()
		return err
	}

	outFile, err := os.OpenFile(localPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode)
	if err != nil {
		gz.Close()
		cmd.Process.Kill()
		return err
	}

	_, err = io.Copy(outFile, gz)
	gz.Close()
	outFile.Close()
	cmd.Wait()

	if err != nil {
		return err
	}

	os.Chtimes(localPath, fi.ModTime, fi.ModTime)
	return nil
}

func (e *Engine) pushFiles(files []checksum.FileInfo, toDelete []string) error {
	totalSize := int64(0)
	for _, f := range files {
		totalSize += f.Size
	}
	bar := ui.NewProgressBar(totalSize, "Upload  ")

	// Crea directory remote in batch
	dirs := make(map[string]bool)
	for _, f := range files {
		dir := filepath.Dir(f.Path)
		if dir != "." && dir != "" {
			dirs[dir] = true
		}
	}
	if len(dirs) > 0 {
		dirList := make([]string, 0, len(dirs))
		for d := range dirs {
			dirList = append(dirList, "'"+e.opts.RemotePath+"/"+d+"'")
		}
		e.client.Run("mkdir -p " + strings.Join(dirList, " "))
	}

	for _, f := range files {
		localPath := filepath.Join(e.opts.LocalPath, filepath.FromSlash(f.Path))
		remotePath := e.opts.RemotePath + "/" + f.Path

		data, err := os.ReadFile(localPath)
		if err != nil {
			if e.opts.Verbose {
				ui.Warn(fmt.Sprintf("Skip %s: %v", f.Path, err))
			}
			continue
		}

		reader := bytes.NewReader(data)
		if err := e.client.WriteFile(remotePath, reader, f.Size, f.Mode); err != nil {
			if e.opts.Verbose {
				ui.Warn(fmt.Sprintf("Errore upload %s: %v", f.Path, err))
			}
			continue
		}

		e.stats.Transferred++
		e.stats.TotalBytes += f.Size
		bar.Add(f.Size)
	}
	bar.Finish()

	if len(toDelete) > 0 {
		deletePaths := make([]string, len(toDelete))
		for i, path := range toDelete {
			deletePaths[i] = "'" + e.opts.RemotePath + "/" + path + "'"
		}
		for i := 0; i < len(deletePaths); i += 100 {
			end := i + 100
			if end > len(deletePaths) {
				end = len(deletePaths)
			}
			e.client.Run("rm -f " + strings.Join(deletePaths[i:end], " "))
		}
		e.stats.Deleted = len(toDelete)
		ui.Ok(fmt.Sprintf("Eliminati %d file remoti", len(toDelete)))
	}
	return nil
}
