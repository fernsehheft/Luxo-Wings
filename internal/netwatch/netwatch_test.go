package netwatch

import (
	"bufio"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseConntrack(t *testing.T) {
	data := `ipv4     2 tcp      6 431999 ESTABLISHED src=203.0.113.5 dst=198.51.100.1 sport=51000 dport=25565 packets=10 bytes=1200 src=172.18.0.2 dst=203.0.113.5 sport=25565 dport=51000 packets=8 bytes=4000 [ASSURED] mark=0 zone=0 use=2
ipv4     2 udp      17 29 src=172.18.0.3 dst=162.159.128.233 sport=40000 dport=443 src=162.159.128.233 dst=198.51.100.1 sport=443 dport=40000 mark=0 zone=0 use=2
ipv4     2 icmp     1 29 src=1.1.1.1 dst=198.51.100.1 type=8 code=0 id=1 src=198.51.100.1 dst=1.1.1.1 type=0 code=0 id=1 mark=0 use=1
`
	got := parseConntrack(bufio.NewScanner(strings.NewReader(data)))
	if len(got) != 2 {
		t.Fatalf("erwartet 2 Verbindungen (ICMP übersprungen), bekam %d", len(got))
	}
	c := got[0]
	if c.Protocol != "tcp" || c.State != "ESTABLISHED" || c.SrcIP != "203.0.113.5" || c.DstPort != 25565 ||
		c.ContainerIP != "172.18.0.2" || c.BytesIn != 1200 || c.BytesOut != 4000 {
		t.Fatalf("falsch zerlegt: %+v", c)
	}
	if got[1].Protocol != "udp" || got[1].SrcIP != "172.18.0.3" || got[1].DstPort != 443 {
		t.Fatalf("UDP falsch: %+v", got[1])
	}
}

func TestParseProcNet(t *testing.T) {
	data := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:63DD 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 1 1
   1: 020012AC:63DD 0571CBCB:C738 01 00000000:00000000 00:00000000 00000000  1000        0 2 1
`
	got := parseProcNet(data)
	if len(got) != 1 {
		t.Fatalf("erwartet 1 (LISTEN übersprungen), bekam %d", len(got))
	}
	c := got[0]
	if c.DstIP != "172.18.0.2" || c.DstPort != 25565 || c.SrcIP != "203.203.113.5" || c.SrcPort != 51000 || c.State != "ESTABLISHED" {
		t.Fatalf("falsch zerlegt: %+v", c)
	}
}

func TestNormalize(t *testing.T) {
	ok := []string{"203.0.113.5", "203.0.113.0/24", "2001:db8::1", "2001:db8::/48"}
	for _, s := range ok {
		if _, _, err := normalize(s); err != nil {
			t.Errorf("%s sollte gültig sein: %v", s, err)
		}
	}
	bad := []string{"", "abc", "127.0.0.1", "0.0.0.0", "::1", "10.0.0.0/4", "0.0.0.0/0", "1.2.3.4; rm -rf /"}
	for _, s := range bad {
		if _, _, err := normalize(s); err == nil {
			t.Errorf("%s sollte abgelehnt werden", s)
		}
	}
}

func TestBlockList(t *testing.T) {
	var calls []string
	runCmd = func(name string, args ...string) error {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil
	}
	dir := t.TempDir()
	if err := LoadFirewall(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := AddBlock("203.0.113.5", "test", 0); err != nil {
		// iptables fehlt evtl. im Test-Container → dann nur Prüfung der Eingabe
		if strings.Contains(err.Error(), "not installed") {
			t.Skip("iptables nicht installiert")
		}
		t.Fatal(err)
	}
	if len(Blocks()) != 1 {
		t.Fatalf("Sperre fehlt")
	}
	// Neu laden aus der Datei
	if err := LoadFirewall(dir); err != nil {
		t.Fatal(err)
	}
	if b := Blocks(); len(b) != 1 || b[0].IP != "203.0.113.5" {
		t.Fatalf("Sperre nicht gespeichert: %+v", b)
	}
	if err := RemoveBlock("203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	if len(Blocks()) != 0 {
		t.Fatal("Sperre nicht entfernt")
	}
	_ = filepath.Join
}
