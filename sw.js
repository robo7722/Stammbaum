// Entschlüsselt die Dateien unter baum/ erst im Browser. Der Schlüssel liegt nur auf diesem Gerät.
const BASE=new URL('./',self.location).pathname,E=new TextEncoder
const TY={html:'text/html; charset=utf-8',json:'application/json',webp:'image/webp',woff2:'font/woff2',png:'image/png',jpg:'image/jpeg',svg:'image/svg+xml'}
const keys=()=>new Promise((y,n)=>{const o=indexedDB.open('stammbaum',1);o.onupgradeneeded=()=>o.result.createObjectStore('k');o.onerror=()=>n(o.error);o.onsuccess=()=>{const d=o.result,g=d.transaction('k').objectStore('k').get('k');g.onsuccess=()=>{d.close();y(g.result)};g.onerror=()=>{d.close();n(g.error)}}})
self.addEventListener('install',()=>self.skipWaiting())
self.addEventListener('activate',e=>e.waitUntil(self.clients.claim()))
async function open(p){
  const k=await keys();if(!k)return null
  const h=await crypto.subtle.sign('HMAC',k.mac,E.encode('name\0'+p)),n=[...new Uint8Array(h)].map(b=>b.toString(16).padStart(2,'0')).join('').slice(0,40)
  const r=await fetch(BASE+'d/'+n,{cache:'no-cache'});if(!r.ok)return new Response('',{status:r.status})
  const b=await r.arrayBuffer(),c=await crypto.subtle.decrypt({name:'AES-GCM',iv:b.slice(0,12),additionalData:E.encode(p)},k.aes,b.slice(12))
  return new Response(c,{headers:{'content-type':TY[p.split('.').pop()]||'application/octet-stream','cache-control':/\.(webp|woff2)$/.test(p)?'private, max-age=86400':'no-store'}})}
self.addEventListener('fetch',e=>{const u=new URL(e.request.url);if(u.origin!==location.origin||e.request.method!=='GET'||!u.pathname.startsWith(BASE+'baum/'))return
  const p=decodeURIComponent(u.pathname.slice(BASE.length+5)),q=p===''||p==='index.html'?'web/index.html':p.startsWith('daten/')?p:'seite/'+p
  e.respondWith(open(q).then(r=>r||Response.redirect(BASE)).catch(()=>q==='web/index.html'?Response.redirect(BASE+'?neu'):new Response('',{status:500})))})
