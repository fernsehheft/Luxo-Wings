# Changelog

## v1.0.3
### Neu
* Dateisuche: `GET /api/servers/:server/files/search?directory=/&pattern=…` durchsucht alle Unterordner nach
  Datei-/Ordnernamen (Groß-/Kleinschreibung egal, Symlinks werden nicht verfolgt). Max. 200 Treffer,
  200 000 geprüfte Einträge, 15 s – danach `truncated: true`.

## v1.0.2
### Neu
* Netzwerk-Tracking: `GET /api/system/connections` listet offene Verbindungen (aus conntrack, sonst TCP in den
  Containern) und ordnet sie den Servern zu (Container-IP bzw. Port der Allocation).
* IP-Sperren: `GET/POST/DELETE /api/system/firewall` – eigene iptables-Kette `LUXO-BLOCK` (INPUT + DOCKER-USER),
  optional mit Ablaufzeit, gespeichert in `<root_directory>/firewall.json` und beim Start neu gesetzt.
* `PUT /api/system/daemon-name` – Name in Konsolen-Meldungen (`[<Name> Daemon]: …`) vom Panel aus ändern,
  wirkt sofort und wird in der Konfiguration gespeichert.

## v1.0.1
### Sicherheit
* Bibliotheken mit bekannten Lücken aktualisiert: brotli, klauspost/compress, gorilla/websocket.
### Geändert
* Absturz-Meldung: Panels ohne diesen Endpunkt (404) werden still ignoriert.
* Releases entstehen automatisch, wenn sich `VERSION` auf `main` ändert.
* Git-Historie neu begonnen (Grundlage weiterhin Pterodactyl Wings, siehe README).

## v1.0.0
### Neu
* Erste Version von Luxo Wings (Fork von Pterodactyl Wings).
* `GET /api/system/utilization` und `GET /api/system/ips`.
* Absturz-Meldung an das Luxodactyl-Panel.

---

Ältere Versionen: [Changelog von Pterodactyl Wings](https://github.com/pterodactyl/wings/blob/develop/CHANGELOG.md)
(Luxo Wings 1.0.0 basiert auf Pterodactyl Wings 1.12.3).
