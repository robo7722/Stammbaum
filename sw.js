// Entschlüsselt die Dateien unter baum/ erst im Browser. Der Schlüssel liegt nur auf diesem Gerät.
const BASE=new URL('./',self.location).pathname,E=new TextEncoder
const TY={html:'text/html; charset=utf-8',json:'application/json',webp:'image/webp',woff2:'font/woff2',png:'image/png',jpg:'image/jpeg',svg:'image/svg+xml'}
const keys=()=>new Promise((y,n)=>{const o=indexedDB.open('stammbaum',1);o.onupgradeneeded=()=>o.result.createObjectStore('k');o.onerror=()=>n(o.error);o.onsuccess=()=>{const d=o.result,g=d.transaction('k').objectStore('k').get('k');g.onsuccess=()=>{d.close();y(g.result)};g.onerror=()=>{d.close();n(g.error)}}})
self.addEventListener('install',()=>self.skipWaiting())
self.addEventListener('activate',e=>e.waitUntil(self.clients.claim()))
async function open(p){
  const k=await keys();if(!k)return null
  const h=await crypto.subtle.sign('HMAC',k.mac,E.encode('name\0'+p)),n=[...new Uint8Array(h)].map(b=>b.toString(16).padStart(2,'0')).join('').slice(0,40)
  const r=await hol('d/'+n);if(!r.ok)return new Response('',{status:r.status})
  const b=await r.arrayBuffer(),c=await crypto.subtle.decrypt({name:'AES-GCM',iv:b.slice(0,12),additionalData:E.encode(p)},k.aes,b.slice(12))
  return new Response(c,{headers:{'content-type':TY[p.split('.').pop()]||'application/octet-stream','cache-control':/\.(webp|woff2)$/.test(p)?'private, max-age=86400':'no-store'}})}
// Installiert als App: alle Dateien liegen verschlüsselt auf dem Gerät. Erst wenn ein Stand vollständig und geprüft ist, gilt er.
// Im Windows-Programm (127.0.0.1) übernimmt das Programm diese Aufgabe
const AUS=self.location.hostname==='127.0.0.1',LAGER='stammbaum-offline',SU=s=>BASE+'_o/'+s,IN=BASE+'_o/inhalt'
async function lokal(p){if(AUS||!await caches.has(LAGER))return null;const c=await caches.open(LAGER),i=await c.match(IN);if(!i)return null;const s=(await i.json()).dateien[p];return s?await c.match(SU(s))||null:null}
async function hol(p){try{return await fetch(BASE+p,{cache:'no-cache'})}catch(e){const r=await lokal(p);if(r)return r;throw e}}
let läuft=null
async function sichern(sag){
  const a=await fetch(BASE+'inhalt.json',{cache:'no-store'});if(!a.ok)throw Error('inhalt');const roh=await a.text(),neu=JSON.parse(roh).dateien,c=await caches.open(LAGER)
  const L=Object.keys(neu).filter(p=>!p.startsWith('programm/')),da=new Set((await c.keys()).map(r=>new URL(r.url).pathname)),fehlt=L.filter(p=>!da.has(SU(neu[p])));let n=L.length-fehlt.length;sag(n,L.length)
  await Promise.all(Array.from({length:6},async()=>{for(let p;p=fehlt.pop();){const r=await fetch(BASE+p+'?v='+neu[p].slice(0,16));if(!r.ok)throw Error(p);const b=await r.arrayBuffer(),h=[...new Uint8Array(await crypto.subtle.digest('SHA-256',b))].map(x=>x.toString(16).padStart(2,'0')).join('');if(h!==neu[p])throw Error('pruefsumme '+p)
    await c.put(SU(h),new Response(b,{headers:{'content-type':TY[p.split('.').pop()]||'application/octet-stream'}}));sag(++n,L.length)}}))
  await c.put(IN,new Response(roh));const gilt=new Set(L.map(p=>SU(neu[p])).concat(IN));for(const r of await c.keys())if(!gilt.has(new URL(r.url).pathname))await c.delete(r)}
self.addEventListener('message',e=>{if(e.data!=='sichern'||AUS)return;const q=e.source,sag=(n,m)=>q?.postMessage({sichern:[n,m]})
  läuft=läuft||sichern(sag).finally(()=>läuft=null);e.waitUntil(läuft.then(()=>q?.postMessage({sichern:'fertig'}),()=>q?.postMessage({sichern:'fehler'})))})
self.addEventListener('fetch',e=>{const u=new URL(e.request.url);if(u.origin!==location.origin||e.request.method!=='GET'||!u.pathname.startsWith(BASE))return
  if(!u.pathname.startsWith(BASE+'baum/')){if(AUS||u.search.includes('v='))return;const p=decodeURIComponent(u.pathname.slice(BASE.length))||'index.html';if(p!=='stand.txt'&&p!=='inhalt.json')e.respondWith(fetch(e.request).catch(async x=>{const r=await lokal(p);if(r)return r;throw x}));return}
  const p=decodeURIComponent(u.pathname.slice(BASE.length+5)),q=p===''||p==='index.html'?'web/index.html':p.startsWith('daten/')?p:'seite/'+p
  e.respondWith(open(q).then(r=>r||Response.redirect(BASE)).catch(()=>q==='web/index.html'?Response.redirect(BASE+'?neu'):new Response('',{status:500})))})
