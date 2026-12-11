package router

// Luxo Wings: zusätzliche Endpunkte für das Luxodactyl-Panel.

import (
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/fernsehheft/Luxo-Wings/config"
	"github.com/fernsehheft/Luxo-Wings/internal/netwatch"
	"github.com/fernsehheft/Luxo-Wings/router/middleware"
	"github.com/fernsehheft/Luxo-Wings/system"
)

// GET /api/system/utilization – Auslastung des ganzen Rechners (Pelican-kompatibles Format).
func getSystemUtilization(c *gin.Context) {
	c.JSON(http.StatusOK, system.GetUtilization(config.Get().System.Data))
}

// GET /api/system/ips – alle IP-Adressen des Rechners (ohne Loopback), für Allocation-Vorschläge.
func getSystemIps(c *gin.Context) {
	ips := []string{}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
				ips = append(ips, n.IP.String())
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"ip_addresses": ips})
}

// GET /api/system/connections – offene Verbindungen der Node, den Servern zugeordnet (Netzwerk-Tracking).
func getSystemConnections(c *gin.Context) {
	manager := middleware.ExtractManager(c)
	var targets []netwatch.Target
	for _, s := range manager.All() {
		t := netwatch.Target{UUID: s.ID()}
		for _, ports := range s.Config().Allocations.Mappings {
			t.Ports = append(t.Ports, ports...)
		}
		targets = append(targets, t)
	}
	c.JSON(http.StatusOK, netwatch.Collect(c.Request.Context(), targets))
}

// GET /api/system/firewall – Sperrliste.
func getFirewall(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"blocks": netwatch.Blocks()})
}

// POST /api/system/firewall – IP oder Netz sperren. Body: {"ip": "…", "reason": "…", "duration": Sekunden (0 = dauerhaft)}
func postFirewall(c *gin.Context) {
	var data struct {
		IP       string `json:"ip"`
		Reason   string `json:"reason"`
		Duration int64  `json:"duration"`
	}
	if err := c.BindJSON(&data); err != nil {
		return
	}
	b, err := netwatch.AddBlock(data.IP, data.Reason, time.Duration(data.Duration)*time.Second)
	if errors.Is(err, netwatch.ErrInvalidIP) {
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		middleware.CaptureAndAbort(c, err)
		return
	}
	c.JSON(http.StatusOK, b)
}

// DELETE /api/system/firewall?ip=… – Sperre aufheben (Query statt Pfad, weil CIDR ein "/" enthält).
func deleteFirewall(c *gin.Context) {
	err := netwatch.RemoveBlock(c.Query("ip"))
	if errors.Is(err, netwatch.ErrInvalidIP) {
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		middleware.CaptureAndAbort(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Erlaubte Zeichen im Daemon-Namen: Buchstaben, Ziffern, Leerzeichen, . _ - (keine [ ], die würden
// als Farbcode der Konsole gelesen).
var daemonNameRe = regexp.MustCompile(`^[\p{L}\p{N} ._-]{1,40}$`)

// PUT /api/system/daemon-name – Name in Konsolen-Meldungen ("[<Name> Daemon]: …") ändern; wird gespeichert.
func putDaemonName(c *gin.Context) {
	var data struct {
		Name string `json:"name"`
	}
	if err := c.BindJSON(&data); err != nil {
		return
	}
	name := strings.TrimSpace(data.Name)
	if !daemonNameRe.MatchString(name) {
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid name"})
		return
	}
	if config.Get().AppName != name {
		config.Update(func(cfg *config.Configuration) { cfg.AppName = name })
		if err := config.WriteToDisk(config.Get()); err != nil {
			middleware.CaptureAndAbort(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"name": name})
}
