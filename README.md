# Mission

Mission ist ein selbst gehosteter Tagesplaner mit Aufgaben, Zielen, Ideen und Fokus-Zeiterfassung. Die Web-App läuft mit Go und Vue. PostgreSQL speichert Konten, Arbeitsdaten und Anhänge.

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

| Einstellung | Wofür sie verwendet wird |
| --- | --- |
| `MISSION_ORIGIN` | Adresse, unter der du Mission im Browser öffnest. Sie bestimmt auch Einladungslinks und bei HTTPS das Secure-Flag für Sitzungscookies. |
| `MISSION_BIND` | Hostadresse und Port für den App-Container. Standard ist `127.0.0.1:8080`. |
| `POSTGRES_PASSWORD` | Passwort für die interne Datenbank. Die Datenbank veröffentlicht keinen Host-Port. |

Für Zugriff im Heimnetz kannst du beispielsweise `MISSION_ORIGIN=http://mission-server:8080` und `MISSION_BIND=0.0.0.0:8080` setzen. Hinter einem Reverse Proxy auf demselben Host nutzt du deine externe HTTPS-Adresse als Origin und leitest an `127.0.0.1:8080` weiter. Die Origin besteht aus Schema, Host und bei Bedarf Port.

Für ein Update aktualisiere den Projektordner und führe `docker compose up -d --build --wait` erneut aus. Mission führt ausstehende Datenbankmigrationen beim Start aus. PostgreSQL verwendet das benannte Volume `postgres`.

### Konten und Zugang

Öffne **Konten verwalten** in der Seitenleiste oder mit `G U`. Admins können Konten direkt anlegen, Rollen und Sperrstatus ändern, Passwörter setzen und Browser- sowie Clipper-Sitzungen widerrufen. Die Tabelle zeigt die letzte erfolgreiche Anmeldung und die Anzahl noch gültiger Sitzungen. Bei der eigenen Sitzung bleibt das aktuelle Browserfenster angemeldet. Eine Sperre erhält die Arbeitsdaten des Kontos. Ein Einladungslink kann sieben Tage lang einmal eingelöst werden.

Mission meldet Nutzer heute mit lokalen Zugangsdaten an. Für eine spätere OpenID-Connect-Anbindung speichert `account_identities` Anbieter und Nutzerkennung (`issuer` und `subject`) getrennt vom lokalen Konto. Die Zuordnung verweist auf die Konto-ID, damit Aufgaben und Ideen auch bei einer Änderung von Benutzername oder E-Mail beim gleichen Konto bleiben. Ein OIDC-Anbieter und der Anmeldeablauf werden bei der späteren Integration eingerichtet.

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

Stelle die Sicherung in einem frischen PostgreSQL-Volume wieder her, bevor du die App auf dieser Instanz startest.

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
| **Fokus** | Mit `F` den Modus öffnen oder verlassen, mit `Leertaste` den Timer steuern. Unter **Konto → Einstellungen → Fokus** kannst du Module ein- oder ausblenden und ihre Reihenfolge ändern. Pomodoro startet mit 25 Minuten Arbeit und 5 Minuten Pause. Das Reset-Symbol setzt die aktuelle Phase auf ihre ursprüngliche Dauer zurück und erhält die erfasste Aufgabenzeit. |
| **Kalender und Rückblick** | Zeiten ansehen, nachtragen und korrigieren. Im Wochenrückblick Zielstunden vergleichen und eine Reflexion festhalten. |
| **Ideen und Archiv** | Text, Links, Bilder, GIFs und PDFs erfassen. Ideen können angepinnt, kommentiert und in Aufgaben umgewandelt werden. Nach 14 Tagen wandern sie automatisch ins durchsuchbare Archiv. |

`?` öffnet die Kürzelübersicht, `Strg/⌘ K` die Befehlspalette und `Umschalt N` die Schnellerfassung. Die installierte Web-App kann kurze Ideen und Inbox-Aufgaben offline vormerken und bei der nächsten Verbindung übertragen.

Der [Mission Clipper](extension/README.md) speichert Artikel und Videos aus Chrome, Vivaldi oder Edge in Ideen. Im Editor kannst du Bilder per Drag-and-drop einfügen und mit `[[bild.png]]` im Text platzieren. `Strg/⌘ E` wechselt zwischen Schreiben und Lesen.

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
