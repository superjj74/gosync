package ui

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Colori ANSI
var (
	Reset  = "\033[0m"
	Bold   = "\033[1m"
	Dim    = "\033[2m"
	Red    = "\033[31m"
	Green  = "\033[32m"
	Yellow = "\033[33m"
	Blue   = "\033[34m"
	Cyan   = "\033[36m"
)

func color(c, text string) string {
	return c + text + Reset
}

// Header stampa l'header dell'applicazione
func Header(action, source, dest string) {
	fmt.Println()
	fmt.Println(color(Cyan+Bold, "╔══════════════════════════════════════════════════════════╗"))
	fmt.Printf(color(Cyan+Bold, "║")+"  %s  "+color(Cyan+Bold, "║")+"\n",
		color(Bold, fmt.Sprintf("⚡ GOSYNC: %s", strings.ToUpper(action))))
	fmt.Println(color(Cyan+Bold, "╚══════════════════════════════════════════════════════════╝"))
	fmt.Println()
	fmt.Printf("  %s  %s\n", color(Dim, "Da:"), color(Bold, source))
	fmt.Printf("  %s  %s\n", color(Dim, "A: "), color(Bold, dest))
	fmt.Println()
}

// TaskStart stampa l'inizio di un task
func TaskStart(step, total int, title string) {
	fmt.Println()
	fmt.Printf("  %s %s\n",
		color(Blue+Bold, fmt.Sprintf("[%d/%d]", step, total)),
		color(Bold, title))
	fmt.Printf("  %s\n", color(Dim, strings.Repeat("─", 50)))
}

func Ok(msg string)   { fmt.Printf("  %s  %s\n", color(Green, "✔"), msg) }
func Warn(msg string)  { fmt.Printf("  %s  %s\n", color(Yellow, "⚠"), msg) }
func Err(msg string)   { fmt.Printf("  %s  %s\n", color(Red, "✘"), msg) }
func Info(msg string)  { fmt.Printf("  %s  %s\n", color(Cyan, "➜"), msg) }

// ProgressBar è una barra di progresso
type ProgressBar struct {
	total   int64
	current int64
	label   string
	mu      sync.Mutex
	done    bool
	start   time.Time
}

func NewProgressBar(total int64, label string) *ProgressBar {
	return &ProgressBar{total: total, label: label, start: time.Now()}
}

func (p *ProgressBar) Add(n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.done {
		return
	}
	p.current += n
	p.render()
}

func (p *ProgressBar) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.current = p.total
	p.done = true
	p.render()
	fmt.Fprintln(os.Stderr)
}

func (p *ProgressBar) render() {
	width := 35
	var percent float64
	if p.total > 0 {
		percent = float64(p.current) / float64(p.total) * 100
	}
	filled := int(percent / 100 * float64(width))
	if filled > width {
		filled = width
	}
	empty := width - filled

	bar := strings.Repeat("█", filled) + strings.Repeat("░", empty)

	elapsed := time.Since(p.start).Seconds()
	speed := ""
	if elapsed > 0 && p.current > 0 {
		bps := float64(p.current) / elapsed
		if bps > 1024*1024 {
			speed = fmt.Sprintf("%.1f MB/s", bps/1024/1024)
		} else if bps > 1024 {
			speed = fmt.Sprintf("%.1f KB/s", bps/1024)
		} else {
			speed = fmt.Sprintf("%.0f B/s", bps)
		}
	}

	fmt.Fprintf(os.Stderr, "\r  %s [%s] %3.0f%%  %s/%s  %s",
		color(Cyan, p.label), color(Green, bar),
		percent, formatSize(p.current), formatSize(p.total),
		color(Dim, speed))
}

// Spinner è uno spinner animato
type Spinner struct {
	message string
	done    chan bool
	mu      sync.Mutex
	active  bool
}

var spinnerChars = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func NewSpinner(message string) *Spinner {
	return &Spinner{message: message, done: make(chan bool, 1)}
}

func (s *Spinner) Start() {
	s.mu.Lock()
	s.active = true
	s.mu.Unlock()
	go func() {
		i := 0
		for {
			select {
			case <-s.done:
				return
			default:
				fmt.Fprintf(os.Stderr, "\r  %s %s... ",
					color(Yellow, spinnerChars[i%len(spinnerChars)]), s.message)
				i++
				time.Sleep(100 * time.Millisecond)
			}
		}
	}()
}

func (s *Spinner) Stop(success bool, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active {
		return
	}
	s.active = false
	s.done <- true
	if success {
		fmt.Fprintf(os.Stderr, "\r  %s  %-60s\n", color(Green, "✔"), msg)
	} else {
		fmt.Fprintf(os.Stderr, "\r  %s  %-60s\n", color(Red, "✘"), msg)
	}
}

// Summary stampa il riepilogo finale
func Summary(transferred, skipped, deleted int, totalBytes int64, duration time.Duration) {
	fmt.Println()
	fmt.Println(color(Green+Bold, "╔══════════════════════════════════════════════════════════╗"))
	fmt.Printf(color(Green+Bold, "║")+"  %s  %s\n", color(Green, "✔"), color(Bold, "SYNC COMPLETATO"))
	fmt.Println(color(Green+Bold, "╠══════════════════════════════════════════════════════════╣"))
	fmt.Printf(color(Green+Bold, "║")+"  %s  %s\n", color(Dim, "Trasferiti:"), color(Bold, fmt.Sprintf("%d file (%s)", transferred, formatSize(totalBytes))))
	fmt.Printf(color(Green+Bold, "║")+"  %s  %s\n", color(Dim, "Saltati:   "), color(Bold, fmt.Sprintf("%d file", skipped)))
	if deleted > 0 {
		fmt.Printf(color(Green+Bold, "║")+"  %s  %s\n", color(Dim, "Eliminati: "), color(Bold, fmt.Sprintf("%d file", deleted)))
	}
	fmt.Printf(color(Green+Bold, "║")+"  %s  %s\n", color(Dim, "Durata:    "), color(Bold, fmt.Sprintf("%dm %ds", int(duration.Minutes()), int(duration.Seconds())%60)))
	fmt.Println(color(Green+Bold, "╚══════════════════════════════════════════════════════════╝"))
	fmt.Println()
}

func DryRunSummary(toTransfer, toDelete []string) {
	fmt.Println()
	fmt.Println(color(Yellow+Bold, "╔══════════════════════════════════════════════════════════╗"))
	fmt.Printf(color(Yellow+Bold, "║")+"  %s  %s\n", color(Yellow, "⚠"), color(Bold, "DRY RUN - nessuna modifica"))
	fmt.Println(color(Yellow+Bold, "╠══════════════════════════════════════════════════════════╣"))
	if len(toTransfer) > 0 {
		fmt.Printf(color(Yellow+Bold, "║")+"  %s\n", color(Bold, fmt.Sprintf("Da trasferire: %d", len(toTransfer))))
		max := 20
		for i, f := range toTransfer {
			if i >= max {
				fmt.Printf(color(Yellow+Bold, "║")+"    %s\n", color(Dim, fmt.Sprintf("... e altri %d", len(toTransfer)-max)))
				break
			}
			fmt.Printf(color(Yellow+Bold, "║")+"    %s %s\n", color(Green, "+"), f)
		}
	}
	if len(toDelete) > 0 {
		fmt.Printf(color(Yellow+Bold, "║")+"  %s\n", color(Bold, fmt.Sprintf("Da eliminare: %d", len(toDelete))))
		for _, f := range toDelete {
			fmt.Printf(color(Yellow+Bold, "║")+"    %s %s\n", color(Red, "-"), f)
		}
	}
	fmt.Println(color(Yellow+Bold, "╚══════════════════════════════════════════════════════════╝"))
	fmt.Println()
}

func formatSize(bytes int64) string {
	if bytes >= 1024*1024*1024 {
		return fmt.Sprintf("%.1fGB", float64(bytes)/(1024*1024*1024))
	} else if bytes >= 1024*1024 {
		return fmt.Sprintf("%.1fMB", float64(bytes)/(1024*1024))
	} else if bytes >= 1024 {
		return fmt.Sprintf("%.1fKB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%dB", bytes)
}
