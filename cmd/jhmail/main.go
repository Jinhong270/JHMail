package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/Jinhong270/JHMail/web"
	"golang.org/x/net/netutil"
)

type input struct {
	Email, Password, Code, NewPassword                    string
	ID, Action, Folder, Query, Role, Target, Field, Value string
	IDs, Aliases                                          []string
	Offset, Quota                                         int
	Flag, Admin, Enabled                                  bool
	Name, Description, Domain, Address                    string
	Subject, Text, To, Cc, Bcc, From, ReplyID, DraftID    string
	Files                                                 []fileRef
	Spam, Reject                                          float64
}

func main() {
	listen := flag.String("https", "127.0.0.1:8443", "HTTPS address")
	plain := flag.String("http", "", "HTTP redirect and ACME address")
	host := flag.String("host", "", "Public Webmail host, with port when nonstandard")
	coreURL := flag.String("core", "http://127.0.0.1:18080", "Loopback mail endpoint")
	dir := flag.String("state", "/var/lib/jhmail/web", "Encrypted state directory")
	acme := flag.String("challenges", "/var/lib/jhmail/challenges", "Challenge webroot")
	cert := flag.String("cert", "/var/lib/jhmail/tls/fullchain.pem", "TLS certificate chain")
	key := flag.String("key", "/var/lib/jhmail/tls/privkey.pem", "TLS private key")
	challengeOnly := flag.Bool("challenge-only", false, "Only handle HTTP-01 validation and redirects")
	flag.Parse()
	origin := "https://" + strings.ToLower(*host)
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.Host != *host || u.User != nil || u.Path != "" {
		log.Fatal("Invalid host")
	}
	up, err := url.Parse(*coreURL)
	if err != nil || up.Scheme != "http" || up.Hostname() != "127.0.0.1" || up.User != nil || up.Port() == "" || up.Path != "" || up.RawQuery != "" || up.Fragment != "" {
		log.Fatal("Invalid core endpoint")
	}
	if os.Geteuid() == 0 {
		log.Fatal("Use a dedicated service account")
	}
	if f, err := os.Stat(*dir); err != nil || !f.IsDir() || f.Mode().Perm()&0077 != 0 {
		log.Fatal("Private state directory required")
	}
	s := &server{
		core: newCore(*coreURL, origin), origin: origin, host: *host, dir: *dir, acme: *acme,
		sessions: map[[32]byte]*session{}, limits: map[string]bucket{}, locations: map[string]string{},
		usedCodes: map[[32]byte]time.Time{}, sendHits: map[string][]time.Time{},
		active: make(chan struct{}, 32), auths: make(chan struct{}, 2), uploads: make(chan struct{}, 3), heavy: make(chan struct{}, 3),
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go s.sweep(ctx)
	errorsCh := make(chan error, 2)
	serve := func(address string, h http.Handler, secure bool) *http.Server {
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 6 * time.Second, ReadTimeout: 90 * time.Second, WriteTimeout: 100 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
			TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}, ErrorLog: log.New(io.Discard, "", 0)}
		ln, err := net.Listen("tcp", address)
		if err != nil {
			log.Fatal(err)
		}
		ln = netutil.LimitListener(ln, 96)
		go func() {
			if secure {
				errorsCh <- srv.ServeTLS(ln, *cert, *key)
			} else {
				errorsCh <- srv.Serve(ln)
			}
		}()
		return srv
	}
	var servers []*http.Server
	if !*challengeOnly {
		handler := s.handler()
		debug.FreeOSMemory()
		servers = append(servers, serve(*listen, handler, true))
	} else if *plain == "" {
		log.Fatal("An HTTP address is required")
	}
	if *plain != "" {
		servers = append(servers, serve(*plain, http.HandlerFunc(s.redirectHTTP), false))
	}
	s.record("started", "", "")
	select {
	case <-ctx.Done():
	case e := <-errorsCh:
		if !errors.Is(e, http.ErrServerClosed) {
			log.Fatal(e)
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, srv := range servers {
		srv.Shutdown(shutdown)
	}
	s.http.CloseIdleConnections()
}

func (s *server) redirectHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "HTTPS required", 400)
		return
	}
	p := "/.well-known/acme-challenge/"
	if strings.HasPrefix(r.URL.Path, p) && idPattern.MatchString(strings.TrimPrefix(r.URL.Path, p)) {
		w.Header().Set("Content-Type", "text/plain")
		http.ServeFile(w, r, filepath.Join(s.acme, r.URL.Path))
		return
	}
	http.Redirect(w, r, s.origin+"/", http.StatusPermanentRedirect)
}

func asset(path string, zip *gzip.Writer) http.HandlerFunc {
	data, err := web.Assets.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	digest := sha256.Sum256(data)
	tag := "W/\"" + hex.EncodeToString(digest[:12]) + "\""
	var z bytes.Buffer
	zip.Reset(&z)
	zip.Write(data)
	zip.Close()
	ctype := map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml"}[filepath.Ext(path)]
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", "public, max-age=0, must-revalidate")
		w.Header().Set("ETag", tag)
		w.Header().Set("Vary", "Accept-Encoding")
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(304)
			return
		}
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			w.Write(z.Bytes())
		} else {
			w.Write(data)
		}
	}
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	zip, _ := gzip.NewWriterLevel(io.Discard, gzip.BestCompression)
	files, err := web.Assets.ReadDir(".")
	if err != nil {
		log.Fatal(err)
	}
	for _, file := range files {
		name := file.Name()
		handler := asset(name, zip)
		if name == "index.html" {
			mux.HandleFunc("GET /{$}", handler)
			mux.HandleFunc("GET /admin", handler)
		} else {
			mux.HandleFunc("GET /"+name, handler)
		}
	}
	mux.HandleFunc("POST /api/{op}", s.api)
	mux.HandleFunc("GET /file/{message}/{index}", s.download)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Strict-Transport-Security", "max-age=31536000")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; font-src 'none'")
		h.Set("Cache-Control", "no-store")
		if !strings.EqualFold(r.Host, s.host) {
			http.Error(w, "Invalid host", 421)
			return
		}
		if !s.allow("ip:"+peer(r), 420, time.Minute) {
			http.Error(w, "Slow down", 429)
			return
		}
		select {
		case s.active <- struct{}{}:
			defer func() { <-s.active }()
		default:
			http.Error(w, "Busy", 503)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 85*time.Second)
		defer cancel()
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func reply(w http.ResponseWriter, r any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		p := errCore
		errors.As(err, &p)
		w.WriteHeader(p.status)
		r = object{"error": p.code}
	} else if r == nil {
		r = object{"ok": true}
	}
	json.NewEncoder(w).Encode(r)
}

func (s *server) api(w http.ResponseWriter, r *http.Request) {
	result, err := s.process(w, r)
	reply(w, result, err)
}

func (s *server) process(w http.ResponseWriter, r *http.Request) (any, error) {
	op := r.PathValue("op")
	if r.Header.Get("Origin") != s.origin || r.Header.Get("X-JHMail") != "1" {
		return nil, errDenied
	}
	var in input
	if op != "upload" {
		mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mt != "application/json" {
			return nil, errInput
		}
		limit := int64(32 << 10)
		if op == "submit" || op == "draft" {
			limit = 2 << 20
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(&struct{}{}) != io.EOF {
			return nil, errInput
		}
	}
	if op == "login" {
		return s.login(w, r, in)
	}
	v, err := s.lookup(r)
	if err != nil {
		return nil, err
	}
	if op != "session" && !equal(r.Header.Get("X-CSRF"), v.csrf) {
		return nil, errDenied
	}
	if op == "logout" {
		s.logout(w, v)
		return nil, nil
	}
	cl, err := s.connect(r.Context(), v)
	if err != nil {
		return nil, err
	}
	if !s.allow("session:"+v.account, 240, time.Minute) {
		return nil, errLimit
	}
	if strings.HasPrefix(op, "admin-") {
		if !v.admin || !v.mfa {
			return nil, errDenied
		}
		p, err := cl.permissions()
		if err != nil {
			return nil, err
		}
		if !adminPermissions(p) {
			return nil, errDenied
		}
		result, err := s.admin(cl, v, op, in)
		if err == nil && !strings.HasPrefix(op, "admin-get") {
			s.record(op, v.email, peer(r))
		}
		return result, err
	}
	switch op {
	case "session":
		return v.profile(), nil
	case "folders":
		return cl.folders()
	case "list":
		return cl.messages(in)
	case "open":
		select {
		case s.heavy <- struct{}{}:
			defer func() { <-s.heavy }()
		default:
			return nil, errLimit
		}
		return cl.open(in.ID)
	case "change":
		return nil, cl.change(in)
	case "folder":
		return cl.folder(in)
	case "upload":
		return s.upload(w, r, cl)
	case "submit", "draft":
		if !s.allow("compose:"+v.account, 25, time.Minute) {
			return nil, errLimit
		}
		return s.compose(cl, v, in, op == "submit", peer(r))
	case "outbox":
		return cl.outbox()
	case "preferences", "password", "otp-start", "otp-enable", "otp-disable", "app-add", "app-remove", "rule-add", "rule-remove", "rule-toggle", "sender-add", "sender-remove":
		result, err := s.settings(cl, v, op, in, peer(r))
		if err == nil && (op == "password" || op == "otp-enable" || op == "otp-disable") {
			setCookie(w, "", -1)
			s.invalidate(v.account)
		}
		return result, err
	default:
		return nil, errMissing
	}
}

func (s *server) busy() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions), len(s.active)
}

func sizeLimit(i int64) string { return fmt.Sprintf("%d", i) }
