// Offline-Fassung der Seite. Das Programm zeigt dieselben verschlüsselten Dateien wie die Webseite,
// gespeichert auf diesem Rechner, und holt neue Stände, sobald Internet da ist.
// Der Anfangsbestand hängt als ZIP hinten an der .exe; die Seite fügt beides beim Herunterladen zusammen.
// Bauen: siehe README
package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	basis    = "/Stammbaum/"
	kennung  = "stammbaum-offline"
	maxDatei = 100 << 20
)

type inhalt struct {
	Zeit    int64             `json:"zeit"`
	Dateien map[string]string `json:"dateien"` // Pfad -> SHA-256
}

var (
	quelle  = flag.String("quelle", "https://robo7722.github.io/Stammbaum/", "Adresse der Webseite")
	ordner  = flag.String("ordner", "", "Speicherort der Daten")
	port    = flag.Int("port", 47722, "erster Port")
	stumm   = flag.Bool("ohne-fenster", false, "kein Fenster öffnen")
	shaForm = regexp.MustCompile(`^[0-9a-f]{64}$`)
	typen   = map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".json": "application/json", ".txt": "text/plain; charset=utf-8", ".png": "image/png", ".woff2": "font/woff2"}
)

type lager struct {
	dir     string
	mu      sync.RWMutex
	jetzt   *inhalt
	holt    sync.Mutex
	geprüft atomic.Int64
	anfrage atomic.Int64
	client  *http.Client
}

func (l *lager) objekt(sha string) string { return filepath.Join(l.dir, "objekte", sha) }

func lies(b []byte) (*inhalt, error) {
	var i inhalt
	if err := json.Unmarshal(b, &i); err != nil {
		return nil, err
	}
	if i.Zeit <= 0 || i.Dateien["index.html"] == "" || i.Dateien["sw.js"] == "" {
		return nil, errors.New("unvollständiges Verzeichnis")
	}
	for _, s := range i.Dateien {
		if !shaForm.MatchString(s) {
			return nil, errors.New("ungültige Prüfsumme")
		}
	}
	return &i, nil
}

// Erst in eine Hilfsdatei, dann umbenennen: ein Abbruch hinterlässt nie eine halbe Datei
func schreib(ziel string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(ziel), "neu-*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), ziel)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func (l *lager) leg(sha string, b []byte) error {
	s := sha256.Sum256(b)
	if hex.EncodeToString(s[:]) != sha {
		return errors.New("Prüfsumme stimmt nicht")
	}
	return schreib(l.objekt(sha), b)
}

func (l *lager) hat(sha string) bool {
	st, err := os.Stat(l.objekt(sha))
	return err == nil && st.Mode().IsRegular()
}

// Erst wenn jede Datei da ist, wird auf den neuen Stand umgeschaltet
func (l *lager) setz(i *inhalt, roh []byte) error {
	for p, s := range i.Dateien {
		if !l.hat(s) {
			return fmt.Errorf("%s fehlt", p)
		}
	}
	if err := schreib(filepath.Join(l.dir, "inhalt.json"), roh); err != nil {
		return err
	}
	l.mu.Lock()
	l.jetzt = i
	l.mu.Unlock()
	behalten := map[string]bool{}
	for _, s := range i.Dateien {
		behalten[s] = true
	}
	e, _ := os.ReadDir(filepath.Join(l.dir, "objekte"))
	for _, d := range e {
		if shaForm.MatchString(d.Name()) && !behalten[d.Name()] {
			os.Remove(l.objekt(d.Name()))
		}
	}
	return nil
}

func (l *lager) stand() *inhalt {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.jetzt
}

func (l *lager) ausOrdner() {
	b, err := os.ReadFile(filepath.Join(l.dir, "inhalt.json"))
	if err != nil {
		return
	}
	i, err := lies(b)
	if err != nil {
		return
	}
	for _, s := range i.Dateien {
		if !l.hat(s) {
			return
		}
	}
	l.jetzt = i
}

// Mitgelieferter Stand aus der eigenen .exe, falls er neuer ist als der gespeicherte
func (l *lager) ausProgramm() error {
	p, err := os.Executable()
	if err != nil {
		return err
	}
	z, err := zip.OpenReader(p)
	if err != nil {
		return err
	}
	defer z.Close()
	m := map[string]*zip.File{}
	for _, f := range z.File {
		m[f.Name] = f
	}
	hol := func(n string) ([]byte, error) {
		f := m[n]
		if f == nil {
			return nil, fmt.Errorf("%s fehlt im Programm", n)
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(io.LimitReader(r, maxDatei))
	}
	roh, err := hol("inhalt.json")
	if err != nil {
		return err
	}
	i, err := lies(roh)
	if err != nil {
		return err
	}
	if j := l.stand(); j != nil && j.Zeit >= i.Zeit {
		return nil
	}
	for p, s := range i.Dateien {
		if l.hat(s) {
			continue
		}
		b, err := hol(p)
		if err != nil {
			return err
		}
		if err = l.leg(s, b); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return l.setz(i, roh)
}

func (l *lager) lade(ctx context.Context, p, v string) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", *quelle+p+"?v="+v, nil)
	if err != nil {
		return nil, err
	}
	a, err := l.client.Do(r)
	if err != nil {
		return nil, err
	}
	defer a.Body.Close()
	if a.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", p, a.Status)
	}
	return io.ReadAll(io.LimitReader(a.Body, maxDatei))
}

// Nur geänderte Dateien holen. Jeder Fehler lässt den bisherigen Stand unangetastet
func (l *lager) ausNetz() error {
	if !l.holt.TryLock() {
		return nil
	}
	defer l.holt.Unlock()
	l.geprüft.Store(time.Now().Unix())
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
	defer stop()
	roh, err := l.lade(ctx, "inhalt.json", fmt.Sprint(time.Now().UnixNano()))
	if err != nil {
		return err
	}
	i, err := lies(roh)
	if err != nil {
		return err
	}
	if j := l.stand(); j != nil && j.Zeit >= i.Zeit {
		return nil
	}
	type auftrag struct{ p, s string }
	k, fehler := make(chan auftrag), make(chan error, 1)
	var w sync.WaitGroup
	for n := 0; n < 6; n++ {
		w.Add(1)
		go func() {
			defer w.Done()
			for a := range k {
				if ctx.Err() != nil {
					continue
				}
				b, err := l.lade(ctx, a.p, a.s[:16])
				if err == nil {
					err = l.leg(a.s, b)
				}
				if err != nil {
					select {
					case fehler <- fmt.Errorf("%s: %w", a.p, err):
					default:
					}
					stop()
				}
			}
		}()
	}
	for p, s := range i.Dateien {
		if !l.hat(s) {
			k <- auftrag{p, s}
		}
	}
	close(k)
	w.Wait()
	select {
	case err := <-fehler:
		return err
	default:
	}
	return l.setz(i, roh)
}

const warten = `<!DOCTYPE html><html lang="sk"><meta charset="utf-8"><meta http-equiv="refresh" content="4"><title>Rodokmeň</title><body style="margin:0;height:100vh;display:grid;place-items:center;background:#ead9b2;color:#2c1a0d;font:20px/1.5 Georgia,serif;text-align:center"><div><h1 style="color:#6e1a1f">Rodokmeň</h1><p>Údaje sa načítavajú. Raz je potrebný internet.</p><p>Die Daten werden geladen. Dafür ist einmal Internet nötig.</p></div>`

func (l *lager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h, _, err := net.SplitHostPort(r.Host)
	if err != nil || h != "127.0.0.1" && h != "localhost" {
		http.Error(w, "", http.StatusForbidden)
		return
	}
	l.anfrage.Store(time.Now().Unix())
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !strings.HasPrefix(r.URL.Path, basis) {
		http.Redirect(w, r, basis, http.StatusFound)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, basis)
	if p == "_programm" {
		io.WriteString(w, kennung)
		return
	}
	if p == "" || strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	i := l.stand()
	if i == nil {
		go l.ausNetz()
		w.Header().Set("Content-Type", typen[".html"])
		io.WriteString(w, warten)
		return
	}
	// Die Seite fragt beim Öffnen und danach regelmäßig nach stand.txt: erst nach Neuem schauen, dann antworten.
	// So lädt sie Inhalte und Gestaltung gleich in der neuen Fassung. Ohne Internet kommt der gespeicherte Stand
	if p == "stand.txt" {
		fertig := make(chan struct{})
		go func() {
			defer close(fertig)
			if time.Now().Unix()-l.geprüft.Load() > 60 {
				l.ausNetz()
			}
			l.holt.Lock()
			l.holt.Unlock()
		}()
		select {
		case <-fertig:
		case <-time.After(20 * time.Second):
		}
		i = l.stand()
	}
	if p == "inhalt.json" {
		w.Header().Set("Content-Type", typen[".json"])
		http.ServeFile(w, r, filepath.Join(l.dir, "inhalt.json"))
		return
	}
	// Unter baum/ antwortet der Service Worker; ohne ihn zurück zur Passwortseite
	if strings.HasPrefix(p, "baum/") {
		http.Redirect(w, r, basis, http.StatusFound)
		return
	}
	s := i.Dateien[p]
	if s == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(l.objekt(s))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	t := typen[path.Ext(p)]
	if t == "" {
		t = "application/octet-stream"
	}
	w.Header().Set("Content-Type", t)
	w.Header().Set("ETag", `"`+s+`"`)
	http.ServeContent(w, r, "", time.Time{}, f)
}

// Läuft das Programm schon, reicht ein weiteres Fenster
func läuftSchon(adr string) bool {
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	a, err := c.Get("http://" + adr + basis + "_programm")
	if err != nil {
		return false
	}
	defer a.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(a.Body, 100))
	return string(b) == kennung
}

// Eigenes Fenster mit Edge oder Chrome, sonst der normale Browser. Liefert den Prozess, falls das Fenster ihm gehört
func fenster(url, dir string) *exec.Cmd {
	if *stumm {
		return nil
	}
	if runtime.GOOS != "windows" {
		exec.Command("xdg-open", url).Start()
		return nil
	}
	for _, e := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
		for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			b := os.Getenv(v)
			if b == "" {
				continue
			}
			p := filepath.Join(b, e)
			if _, err := os.Stat(p); err != nil {
				continue
			}
			c := exec.Command(p, "--app="+url, "--user-data-dir="+filepath.Join(dir, "fenster"), "--no-first-run", "--no-default-browser-check", "--disable-background-mode", "--window-size=1300,860")
			if c.Start() == nil {
				return c
			}
		}
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	return nil
}

func main() {
	flag.Parse()
	dir := *ordner
	if dir == "" {
		b, err := os.UserCacheDir()
		if err != nil {
			b = os.TempDir()
		}
		dir = filepath.Join(b, "Stammbaum")
	}
	if err := os.MkdirAll(filepath.Join(dir, "objekte"), 0o700); err != nil {
		os.Exit(1)
	}
	var ln net.Listener
	var adr string
	for n := 0; n < 5; n++ {
		adr = fmt.Sprintf("127.0.0.1:%d", *port+n)
		if läuftSchon(adr) {
			fenster("http://"+adr+basis, dir)
			return
		}
		var err error
		if ln, err = net.Listen("tcp", adr); err == nil {
			break
		}
	}
	if ln == nil {
		os.Exit(1)
	}
	l := &lager{dir: dir, client: &http.Client{Timeout: 3 * time.Minute}}
	l.anfrage.Store(time.Now().Unix())
	l.ausOrdner()
	if err := l.ausProgramm(); err != nil {
		fmt.Fprintln(os.Stderr, "Mitgelieferter Stand:", err)
	}
	go http.Serve(ln, l)
	go func() {
		for {
			if err := l.ausNetz(); err != nil {
				fmt.Fprintln(os.Stderr, "Aktualisieren:", err)
			}
			time.Sleep(10 * time.Minute)
		}
	}()
	if c := fenster("http://"+adr+basis, dir); c != nil {
		t := time.Now()
		c.Wait()
		// Endet der Prozess sofort, hat ein schon offenes Fenster übernommen: dann weiterlaufen
		if time.Since(t) > 10*time.Second {
			return
		}
	}
	for time.Now().Unix()-l.anfrage.Load() < 3600 {
		time.Sleep(time.Minute)
	}
}
