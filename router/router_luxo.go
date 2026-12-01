package router

// Luxo Wings: zusätzliche Endpunkte für das Luxodactyl-Panel.

import (
	"net"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/fernsehheft/Luxo-Wings/config"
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
