# Luxo Wings

Daemon (Node-Dienst) für das **Luxodactyl**-Panel. Luxo Wings startet und überwacht die Gameserver in
Docker-Containern, stellt Konsole, Dateien, Backups und SFTP bereit und spricht mit dem Panel.

Luxo Wings ist ein Fork von [Pterodactyl Wings](https://github.com/pterodactyl/wings) (MIT-Lizenz)
und bleibt mit dessen API kompatibel. Zusätzlich:

| Endpunkt / Funktion | Zweck |
| --- | --- |
| `GET /api/system/utilization` | CPU, RAM, Swap, Last und Speicherplatz des **ganzen Rechners** (Pelican-kompatibles Format) |
| `GET /api/system/ips` | IP-Adressen des Rechners (Vorschläge für Allocations) |
| Absturz-Meldung | `POST <panel>/api/remote/servers/:uuid/crash` mit Exit-Code, OOM, „wird neu gestartet“ |

Unterschiede zu Pterodactyl Wings:

- Binärdatei `luxo-wings`, Konfiguration `/etc/luxodactyl/config.yml`
- Daten unter `/var/lib/luxodactyl`, Logs unter `/var/log/luxodactyl`, System-Nutzer `luxodactyl`
- Docker-Netzwerk `luxodactyl_nw`, Netzwerkkarte `luxodactyl0`
- User-Agent `Luxo Wings/v…` (daran erkennt das Panel die Variante)

## Installieren

Am einfachsten über den Installer des Panels (*Install → Wings*). Von Hand:

```bash
curl -L -o /usr/local/bin/luxo-wings \
  https://github.com/fernsehheft/Luxo-Wings/releases/latest/download/luxo-wings_linux_amd64
chmod +x /usr/local/bin/luxo-wings
mkdir -p /etc/luxodactyl   # config.yml aus dem Panel (Node → Konfiguration) hier ablegen
luxo-wings --config /etc/luxodactyl/config.yml
```

## Bauen und testen

```bash
go build -o luxo-wings .
go test ./...
```

Ein Release entsteht durch einen Tag `vX.Y.Z` (GitHub Actions baut amd64 + arm64).

## Lizenz

MIT – siehe `LICENSE`. Copyright der ursprünglichen Wings: Dane Everitt & Contributors.
