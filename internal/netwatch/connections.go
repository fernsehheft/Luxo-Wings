// Package netwatch liefert dem Luxodactyl-Panel einen Blick auf den Netzwerkverkehr der Node:
// welche Verbindungen gerade offen sind, von welcher IP sie kommen und an welchen Server-Container
// sie gehen. Außerdem kann es einzelne IPs per iptables sperren (siehe firewall.go).
package netwatch

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/fernsehheft/Luxo-Wings/environment"
)

// Connection ist eine offene Verbindung (aus Sicht des Clients: Quelle → Ziel).
type Connection struct {
	Protocol string `json:"protocol"`
	SrcIP    string `json:"src_ip"`
	SrcPort  int    `json:"src_port"`
	DstIP    string `json:"dst_ip"`
	DstPort  int    `json:"dst_port"`
	// TCP-Zustand (ESTABLISHED, SYN_RECV …), leer bei UDP
	State string `json:"state"`
	// IP des Containers, an den die Verbindung weitergeleitet wird (falls bekannt)
	ContainerIP string `json:"container_ip,omitempty"`
	// UUID des Servers, zu dem die Verbindung gehört (falls zuordenbar)
	Server string `json:"server,omitempty"`
	// "in" = von außen zum Server, "out" = der Server baut selbst eine Verbindung auf
	Direction string `json:"direction"`
	// Bytes in beide Richtungen (nur wenn conntrack Zählung aktiv hat)
	BytesIn  uint64 `json:"bytes_in,omitempty"`
	BytesOut uint64 `json:"bytes_out,omitempty"`
}

// Target beschreibt einen Server, damit Verbindungen zugeordnet werden können.
type Target struct {
	UUID string
	// Ports aus den Allocations des Servers
	Ports []int
}

// Snapshot ist die Antwort für das Panel.
type Snapshot struct {
	// Woher die Daten kommen: "conntrack" (alle Verbindungen der Node) oder "container" (nur TCP in Containern)
	Source      string       `json:"source"`
	Total       int          `json:"total"`
	Truncated   bool         `json:"truncated"`
	Connections []Connection `json:"connections"`
	CollectedAt time.Time    `json:"collected_at"`
}

// MaxConnections begrenzt die Antwort – bei einem Angriff können es Hunderttausende sein.
const MaxConnections = 5000

// Collect sammelt alle aktuellen Verbindungen und ordnet sie den Servern zu.
func Collect(ctx context.Context, targets []Target) Snapshot {
	snap := Snapshot{CollectedAt: time.Now().UTC()}
	containers := containerIPs(ctx, targets)

	conns, ok := readConntrack(ctx)
	if ok {
		snap.Source = "conntrack"
	} else {
		snap.Source = "container"
		conns = readContainerSockets(ctx, targets)
	}

	byPort := map[int]string{}
	for _, t := range targets {
		for _, p := range t.Ports {
			byPort[p] = t.UUID
		}
	}
	byIP := map[string]string{}
	for uuid, ips := range containers {
		for _, ip := range ips {
			byIP[ip] = uuid
		}
	}

	out := make([]Connection, 0, len(conns))
	for _, c := range conns {
		// Verbindungen vom/zum Rechner selbst (z. B. Panel ↔ Wings) sind uninteressant
		if isLocal(c.SrcIP) && isLocal(c.DstIP) {
			continue
		}
		c.Direction = "in"
		if c.Server == "" {
			if uuid, ok := byIP[c.ContainerIP]; ok {
				c.Server = uuid
			} else if uuid, ok := byIP[c.DstIP]; ok {
				c.Server = uuid
			} else if uuid, ok := byPort[c.DstPort]; ok && c.ContainerIP != "" {
				c.Server = uuid
			} else if uuid, ok := byIP[c.SrcIP]; ok {
				// Ausgehende Verbindung eines Containers (z. B. Bot → Discord): Richtung umdrehen
				c.Server = uuid
				c.Direction = "out"
			}
		}
		out = append(out, c)
	}
	snap.Total = len(out)
	if len(out) > MaxConnections {
		// Zugeordnete Verbindungen zuerst behalten
		sorted := make([]Connection, 0, MaxConnections)
		for _, c := range out {
			if c.Server != "" && len(sorted) < MaxConnections {
				sorted = append(sorted, c)
			}
		}
		for _, c := range out {
			if c.Server == "" && len(sorted) < MaxConnections {
				sorted = append(sorted, c)
			}
		}
		out = sorted
		snap.Truncated = true
	}
	snap.Connections = out
	return snap
}

func isLocal(ip string) bool {
	p := net.ParseIP(ip)
	return p == nil || p.IsLoopback()
}

// containerIPs liefert pro Server die IP-Adressen seines Containers in den Docker-Netzwerken.
func containerIPs(ctx context.Context, targets []Target) map[string][]string {
	out := map[string][]string{}
	cli, err := environment.Docker()
	if err != nil {
		return out
	}
	for _, t := range targets {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		info, err := cli.ContainerInspect(c, t.UUID)
		cancel()
		if err != nil || info.NetworkSettings == nil {
			continue
		}
		for _, n := range info.NetworkSettings.Networks {
			if n == nil {
				continue
			}
			if n.IPAddress != "" {
				out[t.UUID] = append(out[t.UUID], n.IPAddress)
			}
			if n.GlobalIPv6Address != "" {
				out[t.UUID] = append(out[t.UUID], n.GlobalIPv6Address)
			}
		}
	}
	return out
}

// readConntrack liest die Verbindungstabelle des Kernels (/proc/net/nf_conntrack oder `conntrack -L`).
func readConntrack(ctx context.Context) ([]Connection, bool) {
	if f, err := os.Open("/proc/net/nf_conntrack"); err == nil {
		defer f.Close()
		return parseConntrack(bufio.NewScanner(f)), true
	}
	if _, err := exec.LookPath("conntrack"); err == nil {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var buf bytes.Buffer
		cmd := exec.CommandContext(c, "conntrack", "-L", "-o", "extended")
		cmd.Stdout = &buf
		if err := cmd.Run(); err == nil {
			return parseConntrack(bufio.NewScanner(&buf)), true
		}
	}
	return nil, false
}

// parseConntrack zerlegt Zeilen wie
//
//	ipv4 2 tcp 6 431999 ESTABLISHED src=1.2.3.4 dst=5.6.7.8 sport=5555 dport=25565 bytes=… src=172.18.0.2 dst=1.2.3.4 sport=25565 dport=5555 bytes=… [ASSURED] …
//
// Das erste src/dst-Paar ist die Richtung des Clients, das zweite die Antwort. Bei Weiterleitung
// in einen Container (DNAT) steht im zweiten Paar die Container-IP als Quelle.
func parseConntrack(sc *bufio.Scanner) []Connection {
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var out []Connection
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		var c Connection
		seen := map[string]int{}
		for i, f := range fields {
			switch {
			case f == "tcp" || f == "udp" || f == "icmp" || f == "icmpv6" || f == "sctp":
				if c.Protocol == "" {
					c.Protocol = f
				}
			case c.Protocol == "tcp" && c.State == "" && i > 0 && isState(f):
				c.State = f
			case strings.Contains(f, "="):
				k, v, _ := strings.Cut(f, "=")
				n := seen[k]
				seen[k] = n + 1
				switch {
				case k == "src" && n == 0:
					c.SrcIP = v
				case k == "dst" && n == 0:
					c.DstIP = v
				case k == "sport" && n == 0:
					c.SrcPort, _ = strconv.Atoi(v)
				case k == "dport" && n == 0:
					c.DstPort, _ = strconv.Atoi(v)
				case k == "src" && n == 1:
					// Antwortet jemand anderes als das ursprüngliche Ziel → weitergeleitet (Container)
					if v != c.DstIP {
						c.ContainerIP = v
					}
				case k == "bytes" && n == 0:
					c.BytesIn, _ = strconv.ParseUint(v, 10, 64)
				case k == "bytes" && n == 1:
					c.BytesOut, _ = strconv.ParseUint(v, 10, 64)
				}
			}
		}
		if c.Protocol == "" || c.SrcIP == "" || c.Protocol == "icmp" || c.Protocol == "icmpv6" {
			continue
		}
		out = append(out, c)
	}
	return out
}

func isState(s string) bool {
	switch s {
	case "ESTABLISHED", "SYN_SENT", "SYN_RECV", "FIN_WAIT", "CLOSE_WAIT", "LAST_ACK", "TIME_WAIT", "CLOSE", "LISTEN", "SYN_SENT2":
		return true
	}
	return false
}

// readContainerSockets ist der Rückfall ohne conntrack: liest die TCP-Tabelle im Netzwerk-Namespace
// jedes Containers (/proc/<pid>/net/tcp). Dort sieht man die echte Client-IP, aber kein UDP.
func readContainerSockets(ctx context.Context, targets []Target) []Connection {
	cli, err := environment.Docker()
	if err != nil {
		return nil
	}
	var out []Connection
	for _, t := range targets {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		info, err := cli.ContainerInspect(c, t.UUID)
		cancel()
		if err != nil || info.State == nil || info.State.Pid == 0 {
			continue
		}
		for _, file := range []string{"tcp", "tcp6"} {
			data, err := os.ReadFile(fmt.Sprintf("/proc/%d/net/%s", info.State.Pid, file))
			if err != nil {
				continue
			}
			for _, c := range parseProcNet(string(data)) {
				c.Server = t.UUID
				c.ContainerIP = c.DstIP
				out = append(out, c)
			}
		}
	}
	return out
}

var tcpStates = map[string]string{
	"01": "ESTABLISHED", "02": "SYN_SENT", "03": "SYN_RECV", "04": "FIN_WAIT", "05": "FIN_WAIT",
	"06": "TIME_WAIT", "07": "CLOSE", "08": "CLOSE_WAIT", "09": "LAST_ACK", "0B": "CLOSING",
}

// parseProcNet liest /proc/net/tcp(6). Lauschende Sockets werden übersprungen.
// Die Verbindung wird aus Client-Sicht gemeldet: Quelle = Gegenstelle, Ziel = Container.
func parseProcNet(data string) []Connection {
	var out []Connection
	for i, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 4 {
			continue
		}
		state, ok := tcpStates[f[3]]
		if !ok {
			continue // 0A = LISTEN
		}
		lip, lport := hexAddr(f[1])
		rip, rport := hexAddr(f[2])
		if lip == "" || rip == "" {
			continue
		}
		out = append(out, Connection{Protocol: "tcp", SrcIP: rip, SrcPort: rport, DstIP: lip, DstPort: lport, State: state})
	}
	return out
}

// hexAddr wandelt "0100007F:1F90" (Kernel-Schreibweise, Bytes je 4er-Gruppe umgedreht) in IP + Port.
func hexAddr(s string) (string, int) {
	h, p, ok := strings.Cut(s, ":")
	if !ok {
		return "", 0
	}
	port, err := strconv.ParseUint(p, 16, 16)
	if err != nil {
		return "", 0
	}
	raw := make([]byte, len(h)/2)
	for i := range raw {
		b, err := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		if err != nil {
			return "", 0
		}
		raw[i] = byte(b)
	}
	if len(raw) != 4 && len(raw) != 16 {
		return "", 0
	}
	ip := make(net.IP, len(raw))
	for g := 0; g < len(raw); g += 4 {
		ip[g], ip[g+1], ip[g+2], ip[g+3] = raw[g+3], raw[g+2], raw[g+1], raw[g]
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String(), int(port)
	}
	return ip.String(), int(port)
}
