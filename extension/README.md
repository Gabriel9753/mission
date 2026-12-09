# Mission Clipper

## Im Browser einrichten

1. Öffne in der Adressleiste `chrome://extensions`, `vivaldi://extensions` oder `edge://extensions`.
2. Aktiviere **Entwicklermodus** und klicke **Entpackte Erweiterung laden**. Öffne den Ordner `extension` und bestätige **Ordner auswählen**. Im Auswahldialog werden nur Ordner angezeigt. Der Browser liest die `manifest.json` aus dem gewählten Ordner.
3. Öffne das Puzzleteil-Menü in der Symbolleiste und hefte **Mission Clipper** an. Beim ersten Klick auf das Mission-Symbol öffnet sich die Serververbindung.
4. Gib die Server-URL ein und melde dich mit deinem Mission-Konto an. Bestätige den Zugriff auf den Server. Verwende `http://localhost:8080`, wenn Mission auf dem Rechner mit Chrome läuft. Für einen Homeserver gib die Adresse an, unter der sich Mission in Chrome öffnen lässt, bei Bedarf mit Port. Lass Seitenpfade wie `/#/ideen` weg.
5. Öffne einen Artikel oder ein Video und klicke auf das Mission-Symbol. Ein Haken bestätigt, dass die Idee gespeichert wurde.

Per Rechtsklick auf das Mission-Symbol kommst du in die **Optionen** und kannst unter **Letzte Erfassung** die gespeicherte Idee öffnen. YouTube-Seiten speichert der Clipper als Link. Bei erkannten Artikeln übernimmt er Überschriften, Absätze, Listen, Zitate, Tabellen und Codeblöcke als Markdown. Beschriftete Bilder werden als Links übernommen. Wenn kein Artikeltext erkannt wird, landet der Link in Mission.

Nach einem Update der Dateien klicke beim Eintrag **Mission Clipper** unter `chrome://extensions` auf **Neu laden**.

Mozilla Readability und Turndown arbeiten im aktiven Tab. Der Clipper sendet den Inhalt an die konfigurierte Mission-Instanz. Die Anmeldung speichert in der Erweiterung einen eigenen Clipper-Token für Ideen. Über **Abmelden** entfernst du die Verbindung.

## Gebündelte Bibliotheken

Die Erweiterung ist direkt ladbar. In `vendor/` stehen die unveränderten Browser-Dateien aus diesen fest versionierten npm-Tarballs und die zugehörigen Lizenzen:

| Paket | Quelldatei | Datei im Clipper |
|---|---|---|
| `@mozilla/readability@0.6.0` | `package/Readability.js` | `readability.js` |
| `turndown@7.2.5` | `package/dist/turndown.js` | `turndown.js` |
| `turndown-plugin-gfm@1.0.2` | `package/dist/turndown-plugin-gfm.js` | `turndown-plugin-gfm.js` |

Die genauen Stände lassen sich mit `npm pack @mozilla/readability@0.6.0 turndown@7.2.5 turndown-plugin-gfm@1.0.2` beziehen.
