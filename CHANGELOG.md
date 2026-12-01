# Changelog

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
