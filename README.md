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
