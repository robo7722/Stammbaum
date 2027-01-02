#!/usr/bin/env python3
"""Ver- und Entschluesselung des Stammbaums.

  tresor.py entsperren  <zielordner>   entschluesselt d/ in den Zielordner
  tresor.py sperren     <quellordner>  verschluesselt den Quellordner nach d/

Das Passwort kommt aus der Umgebungsvariable STAMMBAUM_PW oder wird abgefragt.
Klartext und Passwort nie committen.
"""
import sys, os, json, time, hmac, hashlib, getpass, pathlib
from cryptography.hazmat.primitives.ciphers.aead import AESGCM

ROOT = pathlib.Path(__file__).resolve().parent.parent
D = ROOT / 'd'; CONF = ROOT / 'schloss.json'; RUNDEN = 1_000_000

def keys(salt, runden):
    pw = os.environ.get('STAMMBAUM_PW') or getpass.getpass('Passwort: ')
    b = hashlib.pbkdf2_hmac('sha256', pw.strip().encode(), salt, runden, 64)
    return AESGCM(b[:32]), b[32:]

def mac(k, *t):
    return hmac.new(k, b'\0'.join(t), hashlib.sha256).digest()

def name(k, p): return mac(k, b'name', p.encode()).hex()[:40]

def seal(a, k, p, data):
    # IV haengt fest an Pfad und Inhalt: gleiche Datei bleibt gleich, git waechst nicht unnoetig
    iv = mac(k, b'iv', p.encode(), hashlib.sha256(data).digest())[:12]
    return iv + a.encrypt(iv, data, p.encode())

def unseal(a, p, blob): return a.decrypt(blob[:12], blob[12:], p.encode())

SHIM = """<script>/* Ersatz fuer die Claude-Umgebung */
window.claude={use:async n=>n==='db'?{collection:c=>({onSnapshot(ok,bad){fetch('daten/'+c+'.json').then(r=>{if(!r.ok)throw Error(r.status);return r.json()}).then(j=>ok({docs:Object.entries(j).map(([id,d])=>({id,data:()=>d})),metadata:{fromCache:false}})).catch(bad)}})}:n==='downloads'?{save:async({filename,data})=>{const u=URL.createObjectURL(data),a=document.createElement('a');a.href=u;a.download=filename;document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(u),60000)}}:null}</script>"""

# Prueft, ob es einen neueren Stand gibt: beim Zurueckkehren wird neu geladen, waehrend der Benutzung erscheint ein Knopf
NEU = """<script>{const V='@@',T=()=>fetch('../stand.txt?'+Date.now(),{cache:'no-store'}).then(r=>r.ok?r.text():V).then(t=>t.trim()).catch(()=>V)
let busy=0;const go=n=>{try{if(sessionStorage.getItem('stand')===n)return false;sessionStorage.setItem('stand',n)}catch{return false}location.reload();return true}
const look=async quiet=>{if(busy||document.hidden)return;busy=1;const n=await T();busy=0;if(!/^[0-9a-f]{12}$/.test(n)||n===V)return
navigator.serviceWorker?.getRegistration().then(r=>r?.update()).catch(()=>{})
if(quiet&&!document.querySelector('dialog[open]')&&go(n))return
if(document.getElementById('neu'))return;const b=document.createElement('button'),sk=(()=>{try{return localStorage.getItem('lg')==='sk'}catch{return false}})();b.id='neu';b.type='button';b.textContent=sk?'Nová verzia: obnoviť':'Neue Version: aktualisieren';b.style.cssText='position:fixed;z-index:99;left:50%;top:10px;transform:translateX(-50%);min-height:48px;padding:8px 20px;font:700 18px Georgia,serif;white-space:nowrap;background:#6e1a1f;color:#fff0cc;border:2px solid #d9b65f;border-radius:3px;box-shadow:0 6px 20px #0007;cursor:pointer';b.onclick=()=>location.reload();document.body.append(b)}
addEventListener('load',()=>look(true));document.addEventListener('visibilitychange',()=>look(true));addEventListener('pageshow',e=>{if(e.persisted)look(true)});setInterval(()=>look(false),120000)}</script>"""

def sperren(src):
    src = pathlib.Path(src)
    if CONF.exists():
        c = json.loads(CONF.read_text()); a, k = keys(bytes.fromhex(c['salz']), c['runden'])
        if unseal(a, 'probe', bytes.fromhex(c['probe'])) != b'stammbaum': sys.exit('Falsches Passwort')
    else:
        salt = os.urandom(16); a, k = keys(salt, RUNDEN)
        CONF.write_text(json.dumps({'salz': salt.hex(), 'runden': RUNDEN, 'probe': seal(a, k, 'probe', b'stammbaum').hex()}))
    files = {p.relative_to(src).as_posix(): p.read_bytes() for p in sorted(src.rglob('*')) if p.is_file() and '.git' not in p.parts}
    out = dict(files)
    stand = hashlib.sha256(''.join(p + hashlib.sha256(b).hexdigest() for p, b in sorted(files.items())).encode() + (SHIM + NEU).encode()).hexdigest()[:12]
    stand = mac(k, b'stand', stand.encode()).hex()[:12]
    html = files['seite/index.html'].decode()
    if '<head>' not in html: sys.exit('index.html ohne <head>')
    # Unter web/ liegt nur die angepasste Startseite; der Rest wird aus seite/ und daten/ gelesen
    out['web/index.html'] = html.replace('<head>', '<head>' + SHIM + NEU.replace('@@', stand), 1).encode()
    out['liste.json'] = json.dumps(sorted(files), ensure_ascii=False).encode()
    D.mkdir(exist_ok=True); keep = set()
    for p, b in out.items():
        n = name(k, p); keep.add(n); blob = seal(a, k, p, b); f = D / n
        if not f.exists() or f.read_bytes() != blob: f.write_bytes(blob)
    for f in D.iterdir():
        if f.name not in keep: f.unlink()
    (ROOT / 'stand.txt').write_text(stand)
    verzeichnis()
    print(len(files), 'Dateien verschluesselt, Stand', stand)

def verzeichnis():
    # Liste aller Dateien mit Pruefsumme, daraus baut und aktualisiert sich das Programm fuer Windows
    paths = ['index.html', 'sw.js', 'schloss.json', 'stand.txt', 'icon.png', 'touch.png', 'app-192.png', 'app-512.png', 'rodokmen.webmanifest', *sorted(p.relative_to(ROOT).as_posix() for p in (ROOT / 'schrift').iterdir()), 'programm/stammbaum.exe'] + [f'd/{f.name}' for f in D.iterdir()]
    dateien = {p: hashlib.sha256((ROOT / p).read_bytes()).hexdigest() for p in sorted(paths)}
    ziel = ROOT / 'inhalt.json'; alt = json.loads(ziel.read_text()) if ziel.exists() else {}
    if alt.get('dateien') != dateien:
        ziel.write_text(json.dumps({'zeit': max(int(time.time()), alt.get('zeit', 0) + 1), 'dateien': dateien}, separators=(',', ':')))

def entsperren(dst):
    c = json.loads(CONF.read_text()); a, k = keys(bytes.fromhex(c['salz']), c['runden']); dst = pathlib.Path(dst)
    if ROOT == dst.resolve() or ROOT in dst.resolve().parents: sys.exit('Zielordner bitte ausserhalb des Repos')
    liste = json.loads(unseal(a, 'liste.json', (D / name(k, 'liste.json')).read_bytes()))
    for p in liste:
        f = dst / p; f.parent.mkdir(parents=True, exist_ok=True); f.write_bytes(unseal(a, p, (D / name(k, p)).read_bytes()))
    print(len(liste), 'Dateien entschluesselt nach', dst)

if __name__ == '__main__':
    if len(sys.argv) != 3 or sys.argv[1] not in ('sperren', 'entsperren'): sys.exit(__doc__)
    globals()[sys.argv[1]](sys.argv[2])
