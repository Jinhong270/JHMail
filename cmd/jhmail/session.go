package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const cookieName = "__Host-jhmail"
const sessionTTL = 8 * time.Hour
const idleTTL = 30 * time.Minute

type session struct {
	mu                                    sync.Mutex
	key                                   [32]byte
	access, refresh, csrf, account, email string
	expires, until, last                  time.Time
	admin, mfa                            bool
	pending                               string
	pendingUntil                          time.Time
}

type bucket struct {
	start time.Time
	count int
}

type auditEntry struct {
	Time  time.Time `json:"time"`
	Event string    `json:"event"`
	User  string    `json:"user,omitempty"`
	IP    string    `json:"ip,omitempty"`
}

type server struct {
	*core
	origin, host, dir, acme       string
	mu                            sync.Mutex
	sessions                      map[[32]byte]*session
	limits                        map[string]bucket
	locations                     map[string]string
	usedCodes                     map[[32]byte]time.Time
	sendHits                      map[string][]time.Time
	auditMu                       sync.Mutex
	active, uploads, auths, heavy chan struct{}
}

func (s *server) record(event, email, ip string) {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	path := filepath.Join(s.dir, "audit.jsonl")
	if info, err := os.Stat(path); err == nil && info.Size() >= 1<<20 {
		os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	json.NewEncoder(f).Encode(auditEntry{time.Now().UTC(), event, email, ip})
}

func (s *server) events() []auditEntry {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	var entries []auditEntry
	for _, f := range []string{"audit.jsonl.1", "audit.jsonl"} {
		file, err := os.Open(filepath.Join(s.dir, f))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(file)
		for sc.Scan() {
			var e auditEntry
			if json.Unmarshal(sc.Bytes(), &e) == nil {
				entries = append(entries, e)
			}
		}
		file.Close()
	}
	slices.Reverse(entries)
	return entries[:min(100, len(entries))]
}

func peer(r *http.Request) string {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

func (s *server) allow(key string, maxCount int, period time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, exists := s.limits[key]
	if !exists && len(s.limits) >= 8192 {
		return false
	}
	if time.Since(b.start) >= period {
		b = bucket{start: time.Now()}
	}
	if b.count >= maxCount {
		return false
	}
	b.count++
	s.limits[key] = b
	return true
}

func (s *server) consumeCode(addr, code string) bool {
	if code == "" {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := sha256.Sum256([]byte(addr + "\x00" + code))
	if time.Now().Before(s.usedCodes[k]) {
		return false
	}
	s.usedCodes[k] = time.Now().Add(100 * time.Second)
	return true
}

func (s *server) sweep(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.mu.Lock()
			var expired []*session
			for k, v := range s.sessions {
				if time.Since(v.last) > idleTTL || time.Now().After(v.until) {
					delete(s.sessions, k)
					expired = append(expired, v)
				}
			}
			for k, v := range s.limits {
				if time.Since(v.start) > time.Hour {
					delete(s.limits, k)
				}
			}
			for k, v := range s.usedCodes {
				if time.Now().After(v) {
					delete(s.usedCodes, k)
				}
			}
			for k, times := range s.sendHits {
				if len(times) == 0 || time.Since(times[len(times)-1]) > time.Hour {
					delete(s.sendHits, k)
				}
			}
			s.mu.Unlock()
			for _, v := range expired {
				s.retire(v)
			}
		}
	}
}

func (s *server) retire(v *session) {
	v.mu.Lock()
	tok := v.refresh
	v.refresh = ""
	v.access = ""
	v.pending = ""
	v.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s.revoke(ctx, tok)
}

func (s *server) invalidate(account string) {
	var old []*session
	s.mu.Lock()
	for k, v := range s.sessions {
		if v.account == account {
			delete(s.sessions, k)
			old = append(old, v)
		}
	}
	s.mu.Unlock()
	for _, v := range old {
		s.retire(v)
	}
}

func (s *server) lookup(r *http.Request) (*session, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil || len(cookie.Value) != 43 {
		return nil, errAuth
	}
	key := sha256.Sum256([]byte(cookie.Value))
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.sessions[key]
	if v == nil || time.Since(v.last) > idleTTL || time.Now().After(v.until) {
		return nil, errAuth
	}
	v.last = time.Now()
	return v, nil
}

func setCookie(w http.ResponseWriter, value string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: seconds, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (s *server) logout(w http.ResponseWriter, v *session) {
	s.mu.Lock()
	delete(s.sessions, v.key)
	s.mu.Unlock()
	setCookie(w, "", -1)
	s.retire(v)
}

func (v *session) setToken(r object) error {
	tok := str(r["access_token"])
	ttl := num(r["expires_in"])
	if tok == "" || ttl < 60 || ttl > 86400*30 {
		return errAuth
	}
	v.access = tok
	if t := str(r["refresh_token"]); t != "" {
		v.refresh = t
	}
	v.expires = time.Now().Add(time.Duration(ttl)*time.Second - 30*time.Second)
	return nil
}

func (s *server) connect(ctx context.Context, v *session) (client, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.access == "" {
		return client{}, errAuth
	}
	if time.Now().After(v.expires) {
		if v.refresh == "" {
			return client{}, errAuth
		}
		res, err := s.json(ctx, "/auth/token", "", url.Values{"client_id": {"jhmail"}, "grant_type": {"refresh_token"}, "refresh_token": {v.refresh}})
		if err != nil || v.setToken(res) != nil {
			return client{}, errAuth
		}
	}
	return client{s.core, ctx, v.access, v.account}, nil
}

func (s *server) login(w http.ResponseWriter, r *http.Request, in input) (object, error) {
	addr := strings.ToLower(strings.TrimSpace(in.Email))
	ip := peer(r)
	if !validEmail(addr) || len(in.Password) > 512 || len(in.Password) == 0 || len(in.Code) > 8 {
		return nil, errAuth
	}
	if !s.allow("auth:"+ip, 14, 5*time.Minute) || !s.allow("user:"+addr, 9, 5*time.Minute) {
		s.record("login_limited", "", ip)
		return nil, errLimit
	}
	select {
	case s.auths <- struct{}{}:
		defer func() { <-s.auths }()
	default:
		return nil, errLimit
	}
	tokens, err := s.authorize(r.Context(), addr, in.Password, in.Code)
	if err != nil {
		if err.Error() != "otpRequired" {
			s.record("login_failed", "", ip)
		}
		return nil, err
	}
	now := time.Now()
	cookie := randomString()
	v := &session{key: sha256.Sum256([]byte(cookie)), csrf: randomString(), last: now, until: now.Add(sessionTTL)}
	if err = v.setToken(tokens); err != nil {
		return nil, err
	}
	accepted := false
	defer func() {
		if !accepted {
			s.retire(v)
		}
	}()
	cl := client{s.core, r.Context(), v.access, ""}
	profile, err := cl.get("/jmap/session")
	if err != nil {
		return nil, err
	}
	v.account = str(obj(profile["primaryAccounts"])[mailCap])
	v.email = str(profile["username"])
	if !idPattern.MatchString(v.account) || !validEmail(v.email) {
		return nil, errAuth
	}
	cl.account = v.account
	p, err := cl.permissions()
	if err != nil {
		return nil, err
	}
	v.admin = adminPermissions(p)
	security, err := cl.singleton("AccountPassword")
	if err != nil {
		return nil, err
	}
	v.mfa = str(obj(security["otpAuth"])["otpUrl"]) != ""
	if v.mfa && (in.Code == "" || !s.consumeCode(v.email, in.Code)) {
		s.record("otp_rejected", v.email, ip)
		return nil, errAuth
	}
	if prev, _ := s.lookup(r); prev != nil {
		s.logout(w, prev)
	}
	s.mu.Lock()
	count := 0
	var oldest *session
	for _, other := range s.sessions {
		if v.account == other.account {
			count++
			if oldest == nil || other.last.Before(oldest.last) {
				oldest = other
			}
		}
	}
	if count >= 5 {
		delete(s.sessions, oldest.key)
	} else {
		oldest = nil
	}
	if len(s.sessions) >= 512 {
		s.mu.Unlock()
		return nil, errLimit
	}
	prevIP := s.locations[v.account]
	if len(s.locations) > 4096 {
		s.locations = map[string]string{}
	}
	s.locations[v.account] = ip
	s.sessions[v.key] = v
	s.mu.Unlock()
	accepted = true
	if oldest != nil {
		s.retire(oldest)
	}
	if prevIP != "" && prevIP != ip {
		s.record("new_ip", v.email, ip)
	}
	s.record("login", v.email, ip)
	setCookie(w, cookie, int(sessionTTL.Seconds()))
	return v.profile(), nil
}

func (v *session) profile() object {
	return object{"email": v.email, "admin": v.admin, "mfa": v.mfa, "csrf": v.csrf, "id": v.account}
}
