# Mission

Mission ist ein selbst gehosteter Tagesplaner mit Aufgaben, Aktivitäten, Zielen, Ideen und Fokus-Zeiterfassung. Die Web-App läuft mit Go und Vue. PostgreSQL speichert Konten, Arbeitsdaten und Anhänge.

## Docker-Start

1. Kopiere `.env.example` nach `.env`. Unter PowerShell geht das mit `Copy-Item .env.example .env`, unter Linux mit `cp .env.example .env`.
2. Setze in `.env` ein eigenes `POSTGRES_PASSWORD` und ein `MISSION_ADMIN_PASSWORD`. Der Benutzername ist standardmäßig `admin`.
3. Starte Mission im Projektordner.

   ```sh
   docker compose up -d --build --wait
   ```

4. Öffne <http://localhost:8080> und melde dich mit dem Admin-Konto an.

Beim ersten Start legt Mission das Admin-Konto an. Du kannst `MISSION_ADMIN_PASSWORD` nach der Anmeldung wieder leeren und den App-Container mit `docker compose up -d app` aktualisieren. Für spätere Passwortänderungen verwende den Wartungsbefehl unten.

## Homeserver

Auf diesem Homeserver läuft Mission als eigener Compose-Stack. Die Cloudflare-Tunnelroute verbindet `https://mission.orcaimation.com` direkt mit `http://mission:8080` im Netzwerk `textbrett_tunnel_network`. Die Homeserver-Ergänzung entfernt die Portfreigabe. PostgreSQL und Adminer bleiben im internen Mission-Netz. Die beiden Startskripte im Hauptverzeichnis starten Authentik mit dem Tunnel vor Mission. [Cloudflare-Tunnelroute](../../services_traefik/README.md)

Im Mission-Verzeichnis startest oder aktualisierst du den Homeserver-Stack so:

```sh
docker compose -f compose.yaml -f compose.homeserver.yaml up -d --build --wait
```

Für die Ersteinrichtung erhält `.env` ein eigenes `POSTGRES_PASSWORD`, ein `MISSION_ADMIN_PASSWORD` und `MISSION_ORIGIN=https://mission.orcaimation.com`. Die lokale `.env` und `oidc.env` gehören mit Dateirechten `0600` auf den Server. Das Datenbankpasswort muss zu den vorhandenen PostgreSQL-Daten passen. Die Standardbefehle mit nur `compose.yaml` sind für eine eigenständige lokale Installation gedacht.

| Einstellung | Wofür sie verwendet wird |
| --- | --- |
| `MISSION_ORIGIN` | Adresse, unter der du Mission im Browser öffnest. Sie bestimmt auch Einladungslinks und bei HTTPS das Secure-Flag für Sitzungscookies. |
| `MISSION_BIND` | Hostadresse und Port bei einer eigenständigen Installation. Standard ist `127.0.0.1:8080`. |
| `POSTGRES_PASSWORD` | Passwort für die interne Datenbank. Die Datenbank veröffentlicht keinen Host-Port. |

Für Zugriff im Heimnetz kannst du beispielsweise `MISSION_ORIGIN=http://mission-server:8080` und `MISSION_BIND=0.0.0.0:8080` setzen. Hinter einem Reverse Proxy auf demselben Host nutzt du deine externe HTTPS-Adresse als Origin und leitest an `127.0.0.1:8080` weiter. Die Origin besteht aus Schema, Host und bei Bedarf Port.

Mission führt ausstehende Datenbankmigrationen beim Start aus. Auf dem Homeserver speichert PostgreSQL Konten, Arbeitsdaten und Anhänge im Verzeichnis `/data/misc/mission_data`. Bei einer eigenständigen Installation mit `compose.yaml` verwendet PostgreSQL das benannte Volume `postgres`. Verwende auf dem Homeserver auch für die folgenden Wartungs- und Sicherungsbefehle beide Compose-Dateien (`docker compose -f compose.yaml -f compose.homeserver.yaml`).

### Konten und Zugang

Öffne **Konten verwalten** in der Seitenleiste oder mit `G U`. Admins können Konten direkt anlegen, Rollen und Sperrstatus ändern, Passwörter setzen und Browser- sowie Clipper-Sitzungen widerrufen. Die Tabelle zeigt die letzte erfolgreiche Anmeldung und die Anzahl noch gültiger Sitzungen. Bei der eigenen Sitzung bleibt das aktuelle Browserfenster angemeldet. Eine Sperre erhält die Arbeitsdaten des Kontos. Ein Einladungslink kann sieben Tage lang einmal eingelöst werden.

### Anmeldung mit Authentik

Der Blueprint **Mission OIDC** legt in Authentik die Anwendung **Mission**, ihren OIDC-Provider und die Gruppe `mission` an. Mission und der Authentik-Worker laden beide `oidc.env`. Kopiere bei einer Neuinstallation `oidc.env.example`, setze `MISSION_OIDC_CLIENT_SECRET` mit `openssl rand -hex 32` und starte den Authentik-Worker anschließend neu. Unter **Customization → Blueprints** kannst du prüfen, ob der Blueprint angewendet wurde.

1. Weise dem gewünschten Authentik-Nutzer die Gruppe `mission` zu. Lege in Mission bei Bedarf unter **Konten verwalten** ein lokales Konto für ihn an.
2. Lies die UUID dieses Authentik-Nutzers aus. Ersetze `AUTHENTIK_NAME` und führe den folgenden Befehl im Hauptverzeichnis aus.

   ```sh
   docker compose -f own_services/authentik/compose.yaml --env-file own_services/authentik/.env \
     exec -T -e MISSION_AUTHENTIK_USERNAME=AUTHENTIK_NAME worker ak shell -c \
     'import os; from authentik.core.models import User; print(User.objects.get(username=os.environ["MISSION_AUTHENTIK_USERNAME"]).uuid)'
   ```

3. Verknüpfe die UUID mit dem gewünschten Mission-Konto. Ersetze `MISSION_NAME` und `AUTHENTIK_UUID` und führe den Befehl im Mission-Verzeichnis aus.

   ```sh
   docker compose -f compose.yaml -f compose.homeserver.yaml \
     exec app mission link-oidc MISSION_NAME AUTHENTIK_UUID
   ```

4. Öffne `https://mission.orcaimation.com` und klicke **Mit Authentik anmelden**. Mission erstellt eine Websitzung für das verknüpfte Konto mit dessen Aufgaben, Ideen und Rollen. Der lokale Login steht für den Browser und den Clipper zur Verfügung. Beim Abmelden in Mission endet die Mission-Sitzung, die Authentik-Sitzung bleibt separat bestehen. Bei einem sofortigen Zugriffsentzug sperrst du das Konto zusätzlich in Mission, um laufende Mission-Sitzungen zu widerrufen.

#### Admin-Passwort zurücksetzen

Trage `MISSION_ADMIN_USERNAME` und das gewünschte `MISSION_ADMIN_PASSWORD` in `.env` ein. Führe dann den Wartungsdienst aus.

```sh
docker compose run --rm --build admin-password
```

Der Befehl setzt das Passwort eines bestehenden aktiven Admin-Kontos und widerruft dessen Sitzungen. Danach kannst du `MISSION_ADMIN_PASSWORD` wieder leeren. Für verdeckte Passworteingabe im Terminal eignet sich `docker compose exec app mission reset-password BENUTZERNAME`. Ohne Startpasswort kannst du das erste Admin-Konto interaktiv über `docker compose exec app mission create-admin admin` anlegen.

### Sicherung und Wiederherstellung

Für eine vollständige Sicherung nutze PostgreSQL. Die Befehle kopieren die Dump-Datei ohne binäre Shell-Umleitung und funktionieren auch unter PowerShell.

```sh
docker compose exec -T db pg_dump -U mission -d mission -Fc -f /tmp/mission.dump
docker compose cp db:/tmp/mission.dump ./mission.dump
```

Stelle die Sicherung in einem frischen PostgreSQL-Datenverzeichnis wieder her, bevor du die App auf dieser Instanz startest.

```sh
docker compose up -d --wait db
docker compose cp ./mission.dump db:/tmp/mission.dump
docker compose exec -T db pg_restore --exit-on-error --single-transaction -U mission -d mission /tmp/mission.dump
docker compose up -d --build --wait
```

**Konto → Daten** bietet zusätzlich JSON für den persönlichen Arbeitsbereich und CSV für persönliche Aufgaben. Gemeinsame Ziele, Konten und Sitzungseinstellungen sind Teil der vollständigen Datenbanksicherung.

### Optionale Dienste

- **Adminer** öffnet sich für Mission-Admins über **Datenbank** in der Seitenleiste. Nutze im separaten Datenbank-Login PostgreSQL mit Server `db`, Datenbank und Benutzer `mission` sowie `POSTGRES_PASSWORD` aus `.env`. Adminer bleibt im internen Docker-Netz.
- **Mailversand** für Adressbestätigung, Passwort-Reset und Wochenmail nutzt `MISSION_SMTP_ADDR` und `MISSION_SMTP_FROM`. Setze `MISSION_SMTP_MODE` auf `starttls` oder `tls` und ergänze bei Bedarf `MISSION_SMTP_USER` und `MISSION_SMTP_PASSWORD`.
- **Ollama** aktivierst du mit `MISSION_OLLAMA_URL`. Die Adresse muss aus dem App-Container erreichbar sein. Für Ollama auf dem Docker-Desktop-Host funktioniert dafür etwa `http://host.docker.internal:11434`.

## Mission nutzen

| Bereich | Was du dort machst |
| --- | --- |
| **Heute und Wochenplan** | Aufgaben erfassen, verschieben und Zielen zuordnen. Überfällige Einzelaufgaben bleiben in Heute sichtbar. Wiederkehrende Aufgaben und verschobene Serientermine lassen sich separat bearbeiten. |
| **Inbox** | Aufgaben ohne Termin sammeln und auf einen der nächsten Tage ziehen. |
| **Aktivitäten** | Mit `G T` wiederkehrende Tätigkeiten öffnen und direkt Zeit buchen. Die Liste bevorzugt wiederkehrende Termine zur gleichen Wochenzeit, danach zuletzt verwendete und häufige Aktivitäten. Ein Klick auf eine Aktivität zeigt ihre Buchungen und Notizen. |
| **Ziele** | Ziehe Aufgaben ohne Ziel auf ein persönliches Ziel oder wähle sie im geöffneten Ziel aus. Aktivitäten lassen sich beim Anlegen und Bearbeiten einem persönlichen Ziel zuordnen. |
| **Fokus** | Mit `F` öffnen oder beim Verlassen pausieren. Die `Leertaste` steuert den Timer. Mit `B` wechselst du zu Heute und lässt den Timer weiterlaufen. Über das Suchfeld wechselst du direkt zwischen Aufgaben und Aktivitäten. Unter **Konto → Einstellungen → Fokus** kannst du Module ein- oder ausblenden und ihre Reihenfolge ändern. Pomodoro startet mit 25 Minuten Arbeit und 5 Minuten Pause. Das Reset-Symbol setzt die aktuelle Phase auf ihre ursprüngliche Dauer zurück und erhält die erfasste Aufgabenzeit. |
| **Kalender und Rückblick** | Zeiten nachtragen, korrigieren und löschen. Eine gelöschte Buchung kannst du 12 Sekunden lang wiederherstellen. Mit **Endzeit festlegen** wandelst du einen laufenden Timer in eine feste Buchung um. Der gebuchte Zeitraum zählt sofort und bleibt für andere Timer gesperrt. Im Wochenrückblick Zielstunden vergleichen und eine Reflexion festhalten. |
| **Ideen und Archiv** | Text, Links, Bilder, GIFs und PDFs erfassen. Ideen können angepinnt, kommentiert und in Aufgaben umgewandelt werden. Nach 14 Tagen wandern sie automatisch ins durchsuchbare Archiv. |

Unter **Konto → Einstellungen → Fokus** kannst du festlegen, wie lange eine Pause zum selben Zeitblock zählt. Standardmäßig sind es fünf Minuten. Bei `0` bleibt jede Unterbrechung sichtbar. Eine andere Buchung dazwischen trennt die Blöcke immer.

`?` öffnet die Kürzelübersicht, `Strg/⌘ K` die Befehlspalette und `Umschalt N` die Schnellerfassung. Mit `/` öffnest du die Suche. In der Befehlspalette sucht `Strg/⌘ Enter` direkt nach deinem Text. Dort kannst du auch eine Aktivität anlegen, Zeit nachtragen oder Anhänge verwalten. Die installierte Web-App kann kurze Ideen und Inbox-Aufgaben offline vormerken und bei der nächsten Verbindung übertragen.

**Teilen auf Android** – Öffne die HTTPS-Adresse in einem Browser, der Mission als WebAPK installiert, etwa Chrome. Wähle im Menü „App installieren“, melde dich in der installierten App an und wähle unter Konto → Einstellungen eine Standard-Collection. Anschließend kannst du in Vivaldi über das Android-Teilen-Menü Mission auswählen. Ohne Vorgabe fragt Mission bei jedem Teilen nach der Collection. Fehlt Mission im Menü, kopiere den Link und nutze „Kopierten Link als Idee speichern“ in der Schnellerfassung.

**Pausen im Kalender** – Pausieren beendet die laufende Buchung. Fortsetzen startet einen neuen Abschnitt ohne Pausenzeit. In der Kalenderansicht erscheinen aufeinanderfolgende Timer derselben Aufgabe oder Aktivität mit bis zu fünf Minuten Abstand als ein Block. Anklicken öffnet die einzelnen Abschnitte. Unter Konto → Einstellungen kannst du die Grenze ändern oder mit 0 ausschalten. Liste und Rückblick verwenden immer die tatsächlichen Buchungen.

**Kurze Timer** – Unter Konto → Einstellungen kannst du die Mindestdauer in Minuten festlegen. Bei 2 werden Timer unter zwei Minuten samt Buchungsnotiz verworfen. 0 deaktiviert die Funktion. Die Mindestdauer gilt pro Timerabschnitt. Manuelle Buchungen bleiben erhalten.

Der [Mission Clipper](extension/README.md) speichert Artikel und Videos aus Chrome, Vivaldi oder Edge in Ideen. Im Editor kannst du Bilder per Drag-and-drop einfügen und mit `[[bild.png]]` im Text platzieren. `Strg/⌘ E` wechselt zwischen Schreiben und Lesen. Mit `Strg/⌘ S` speicherst du eine Idee sofort. Im Editor kannst du die Live-Vorschau zuschalten und im Vollbild schreiben. Unter **Konto → Dateien** kannst du Anhänge suchen, öffnen, herunterladen, umbenennen und löschen.

Unter **Konto → KI und Suche** stellst du Modelle für Zusammenfassungen und Embeddings getrennt ein. Verfügbar sind Google AI Studio, OpenAI, OpenRouter und ein eigener Ollama-Server. Embeddings übertragen die zu indexierenden Inhalte sowie Suchanfragen an das jeweils gewählte Modell. YouTube-Zusammenfassungen verwenden ein videofähiges Gemini-Modell.

## Entwicklung

Go 1.26 und Node.js 22 oder neuer werden benötigt. Baue zuerst das eingebettete Frontend und führe danach im Projektstamm die Go-Tests aus.

```sh
cd web
npm ci
npm run build
cd ..
go test ./...
go build ./cmd/mission
```

Für Vue mit Hot Reload bleibt Go auf Port 8080. Setze `MISSION_ORIGIN=http://localhost:5173`, starte das Backend und führe `npm run dev` in `web` aus. Vite leitet API-Anfragen an Go weiter. Das Backend liest die PostgreSQL-Verbindung aus `DATABASE_URL` oder den `PG*`-Variablen.
