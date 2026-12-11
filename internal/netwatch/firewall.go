package netwatch

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Sperrliste: gesperrte IPs/Netze landen in einer eigenen iptables-Kette "LUXO-BLOCK", die ganz oben
// in INPUT (Verkehr an den Rechner) und DOCKER-USER (Verkehr, der an Container weitergeleitet wird)
// eingehängt ist. Die Liste wird in <root_directory>/firewall.json gespeichert und beim Start neu gesetzt.

const chain = "LUXO-BLOCK"

// Block ist ein Eintrag der Sperrliste.
type Block struct {
	// Einzelne IP oder Netz in CIDR-Schreibweise (z. B. 203.0.113.0/24)
	IP        string    `json:"ip"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
	// Leer = für immer, sonst wird die Sperre danach automatisch aufgehoben
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

var (
	fwMu   sync.Mutex
	fwFile string
	blocks []Block
	// Für Tests austauschbar
	runCmd = func(name string, args ...string) error {
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
		return nil
	}
)

// ErrInvalidIP wird bei ungültigen oder gefährlichen Adressen geliefert.
var ErrInvalidIP = errors.New("invalid or protected ip address")

// normalize prüft die Eingabe und liefert die einheitliche Schreibweise (CIDR oder IP).
func normalize(s string) (string, bool, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "/") {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			return "", false, ErrInvalidIP
		}
		ones, bits := n.Mask.Size()
		// Zu große Netze würden praktisch alles sperren
		if (bits == 32 && ones < 8) || (bits == 128 && ones < 16) || ip.IsLoopback() {
			return "", false, ErrInvalidIP
		}
		return n.String(), ip.To4() == nil, nil
	}
	ip := net.ParseIP(s)
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
		return "", false, ErrInvalidIP
	}
	return ip.String(), ip.To4() == nil, nil
}

func tool(v6 bool) string {
	if v6 {
		return "ip6tables"
	}
	return "iptables"
}

// ensureChain legt die Kette an und hängt sie (einmal) oben in INPUT und DOCKER-USER ein.
func ensureChain(v6 bool) error {
	t := tool(v6)
	if _, err := exec.LookPath(t); err != nil {
		return fmt.Errorf("%s not installed", t)
	}
	if runCmd(t, "-w", "-n", "-L", chain) != nil {
		if err := runCmd(t, "-w", "-N", chain); err != nil {
			return err
		}
	}
	for _, parent := range []string{"INPUT", "DOCKER-USER"} {
		if runCmd(t, "-w", "-n", "-L", parent) != nil {
			continue // DOCKER-USER gibt es nur, wenn Docker iptables verwaltet
		}
		if runCmd(t, "-w", "-C", parent, "-j", chain) != nil {
			if err := runCmd(t, "-w", "-I", parent, "1", "-j", chain); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyRule(ip string, v6 bool, add bool) error {
	t := tool(v6)
	exists := runCmd(t, "-w", "-C", chain, "-s", ip, "-j", "DROP") == nil
	if add && !exists {
		return runCmd(t, "-w", "-A", chain, "-s", ip, "-j", "DROP")
	}
	if !add && exists {
		return runCmd(t, "-w", "-D", chain, "-s", ip, "-j", "DROP")
	}
	return nil
}

func save() error {
	if fwFile == "" {
		return nil
	}
	b, err := json.MarshalIndent(blocks, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(fwFile), 0o700); err != nil {
		return err
	}
	return os.WriteFile(fwFile, b, 0o600)
}

// LoadFirewall liest die gespeicherte Sperrliste und setzt alle Regeln (beim Start von Wings).
func LoadFirewall(rootDir string) error {
	fwMu.Lock()
	defer fwMu.Unlock()
	fwFile = filepath.Join(rootDir, "firewall.json")
	blocks = nil
	if b, err := os.ReadFile(fwFile); err == nil {
		_ = json.Unmarshal(b, &blocks)
	}
	var errs []error
	for _, b := range blocks {
		ip, v6, err := normalize(b.IP)
		if err != nil {
			continue
		}
		if err := ensureChain(v6); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := applyRule(ip, v6, true); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// expire hebt abgelaufene Sperren auf (fwMu muss gehalten werden).
func expire() {
	now := time.Now()
	kept := blocks[:0]
	changed := false
	for _, b := range blocks {
		if b.ExpiresAt != nil && now.After(*b.ExpiresAt) {
			if ip, v6, err := normalize(b.IP); err == nil {
				_ = applyRule(ip, v6, false)
			}
			changed = true
			continue
		}
		kept = append(kept, b)
	}
	blocks = kept
	if changed {
		_ = save()
	}
}

// StartExpiry prüft jede Minute auf abgelaufene Sperren.
func StartExpiry() {
	go func() {
		for range time.Tick(time.Minute) {
			fwMu.Lock()
			expire()
			fwMu.Unlock()
		}
	}()
}

// Blocks liefert die aktuelle Sperrliste (neueste zuerst).
func Blocks() []Block {
	fwMu.Lock()
	defer fwMu.Unlock()
	expire()
	out := append([]Block{}, blocks...)
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// AddBlock sperrt eine IP bzw. ein Netz. duration 0 = dauerhaft.
func AddBlock(raw, reason string, duration time.Duration) (Block, error) {
	ip, v6, err := normalize(raw)
	if err != nil {
		return Block{}, err
	}
	fwMu.Lock()
	defer fwMu.Unlock()
	if err := ensureChain(v6); err != nil {
		return Block{}, err
	}
	if err := applyRule(ip, v6, true); err != nil {
		return Block{}, err
	}
	if len(reason) > 200 {
		reason = reason[:200]
	}
	b := Block{IP: ip, Reason: reason, CreatedAt: time.Now().UTC()}
	if duration > 0 {
		exp := b.CreatedAt.Add(duration)
		b.ExpiresAt = &exp
	}
	kept := blocks[:0]
	for _, x := range blocks {
		if x.IP != ip {
			kept = append(kept, x)
		}
	}
	blocks = append(kept, b)
	return b, save()
}

// RemoveBlock hebt eine Sperre auf.
func RemoveBlock(raw string) error {
	ip, v6, err := normalize(raw)
	if err != nil {
		return err
	}
	fwMu.Lock()
	defer fwMu.Unlock()
	if err := applyRule(ip, v6, false); err != nil {
		return err
	}
	kept := blocks[:0]
	for _, x := range blocks {
		if x.IP != ip {
			kept = append(kept, x)
		}
	}
	blocks = kept
	return save()
}
