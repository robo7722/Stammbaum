# Stammbaum

Private Familienseite. Alle Inhalte in `d/` sind verschlüsselt (AES-256-GCM, Schlüssel per PBKDF2 aus dem Passwort) und werden erst im Browser geöffnet.

Seite: https://robo7722.github.io/Stammbaum/

## Weiterarbeiten

Dieses Repo ist öffentlich. **Niemals Klartext, Namen, Bilder oder das Passwort committen**, auch nicht in Commit-Texten oder Issues.

```
pip install cryptography
export STAMMBAUM_PW='…'
python werkzeug/tresor.py entsperren ../klartext   # vorher immer git pull
# in ../klartext arbeiten: seite/ (index.html, docs.json, bilder/), daten/ (people.json, kin.json), notizen/
python werkzeug/tresor.py sperren ../klartext
git add -A && git commit -m "Stand aktualisiert" && git push
```

## Programm für Windows

`icon.png`, `touch.png` und `schrift/` (freie Schriften, OFL) gehören zur Passwortseite und sind ohne Inhalte öffentlich.

`programm/stammbaum.exe` zeigt dieselben verschlüsselten Dateien offline und holt neue Stände von der Seite. Die Seite hängt beim Herunterladen alle Dateien aus `inhalt.json` an das Programm an (Knopf „Sichern“) und speichert es als `Rodokmeň.exe`. Auch die Gestaltung liegt in diesen Dateien, das Programm übernimmt sie beim Start von selbst. Nur Änderungen an `programm/` selbst brauchen ein neues Herunterladen. `inhalt.json` schreibt `tresor.py sperren` selbst.

Ohne Download geht es als installierte App (Chrome, Edge, Android, iPhone): `rodokmen.webmanifest`, `app-192.png`, `app-512.png`. `sw.js` legt dafür alle verschlüsselten Dateien aus `inhalt.json` auf dem Gerät ab und gleicht sie beim Öffnen ab.

Nach Änderungen an `programm/main.go` neu bauen und danach `sperren` ausführen:

```
cd programm
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o stammbaum.exe .
```
