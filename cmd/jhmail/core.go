package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

type object = map[string]any

const (
	coreCap   = "urn:ietf:params:jmap:core"
	mailCap   = "urn:ietf:params:jmap:mail"
	submitCap = "urn:ietf:params:jmap:submission"
	quotaCap  = "urn:ietf:params:jmap:quota"
	adminCap  = "urn:stalwart:jmap"
	fullScope = "urn:stalwart:oauth:scope:full"
)

var (
	idPattern   = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")
	blobPattern = regexp.MustCompile("^[a-zA-Z0-9_-]{1,512}$")
	errAuth     = fault(401, "signIn")
	errDenied   = fault(403, "forbidden")
	errInput    = fault(400, "invalid")
	errLimit    = fault(429, "rate")
	errCore     = fault(502, "core")
	errMissing  = fault(404, "missing")
	errConflict = fault(409, "conflict")
)

type problem struct {
	status int
	code   string
}

func (p *problem) Error() string             { return p.code }
func fault(status int, code string) *problem { return &problem{status, code} }
func str(v any) string                       { a, _ := v.(string); return a }
func obj(v any) object                       { a, _ := v.(object); return a }
func num(v any) float64                      { a, _ := v.(float64); return a }
func array(v any) []any                      { a, _ := v.([]any); return a }
func first(v any) object {
	a := array(v)
	if len(a) > 0 {
		return obj(a[0])
	}
	return nil
}
func pick(v object, fields ...string) object {
	r := object{}
	for _, k := range fields {
		if x, ok := v[k]; ok {
			r[k] = x
		}
	}
	return r
}
func randomString() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func equal(x, y string) bool { return x != "" && subtle.ConstantTimeCompare([]byte(x), []byte(y)) == 1 }

type core struct {
	base, redirect string
	http           *http.Client
}

func newCore(base, public string) *core {
	return &core{base, public + "/oauth/finish", &http.Client{
		Transport:     &http.Transport{MaxIdleConns: 12, MaxIdleConnsPerHost: 12, MaxConnsPerHost: 20, IdleConnTimeout: 45 * time.Second, ResponseHeaderTimeout: 40 * time.Second, DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *core) request(ctx context.Context, path, token, mime string, body io.Reader, size int64) (*http.Response, error) {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	r, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, errCore
	}
	if size >= 0 {
		r.ContentLength = size
	}
	if mime != "" {
		r.Header.Set("Content-Type", mime)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.http.Do(r)
	if err != nil {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			return nil, fault(413, "tooBig")
		}
		return nil, errCore
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	res.Body.Close()
	switch res.StatusCode {
	case 401:
		return nil, errAuth
	case 403:
		return nil, errDenied
	case 404:
		return nil, errMissing
	case 413:
		return nil, fault(413, "tooBig")
	case 429, 503:
		return nil, errLimit
	case 400, 422:
		return nil, errInput
	}
	return nil, errCore
}

func readResponse(res *http.Response, limit int64) (object, error) {
	defer res.Body.Close()
	var result object
	r := &io.LimitedReader{R: res.Body, N: limit + 1}
	dec := json.NewDecoder(r)
	if dec.Decode(&result) != nil || result == nil || r.N <= 0 {
		return nil, errCore
	}
	return result, nil
}

func (c *core) json(ctx context.Context, path, token string, data any) (object, error) {
	var body io.Reader
	mime := ""
	switch v := data.(type) {
	case url.Values:
		body = strings.NewReader(v.Encode())
		mime = "application/x-www-form-urlencoded"
	case nil:
	default:
		b, err := json.Marshal(data)
		if err != nil {
			return nil, errInput
		}
		body = bytes.NewReader(b)
		mime = "application/json"
	}
	res, err := c.request(ctx, path, token, mime, body, -1)
	if err != nil {
		return nil, err
	}
	return readResponse(res, 6<<20)
}

func (c *core) authorize(ctx context.Context, address, password, otp string) (object, error) {
	state, verifier := randomString(), randomString()
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {"jhmail"}, "redirect_uri": {c.redirect}, "response_type": {"code"}, "scope": {fullScope}, "state": {state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}}
	params := object{"type": "authCode", "accountName": address, "accountSecret": password, "consent": true, "query": q.Encode()}
	if otp != "" {
		params["mfaToken"] = otp
	}
	auth, err := c.json(ctx, "/api/auth", "", params)
	if err != nil {
		if err == errLimit || err == errCore {
			return nil, err
		}
		return nil, errAuth
	}
	if auth["type"] == "mfaRequired" {
		return nil, fault(401, "otpRequired")
	}
	if auth["type"] != "authenticated" {
		return nil, errAuth
	}
	redirect, err := url.Parse(str(auth["location"]))
	if err != nil || redirect.Scheme+"://"+redirect.Host+redirect.Path != c.redirect || redirect.User != nil || !equal(redirect.Query().Get("state"), state) {
		return nil, errCore
	}
	code := redirect.Query().Get("code")
	if code == "" {
		return nil, errAuth
	}
	return c.json(ctx, "/auth/token", "", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.redirect}, "client_id": {"jhmail"}, "code_verifier": {verifier}})
}

func (c *core) revoke(ctx context.Context, tok string) {
	if tok == "" {
		return
	}
	b := url.Values{"client_id": {"jhmail"}, "token": {tok}, "token_type_hint": {"refresh_token"}}
	res, err := c.request(ctx, "/auth/revoke", "", "application/x-www-form-urlencoded", strings.NewReader(b.Encode()), -1)
	if err == nil {
		res.Body.Close()
	}
}

type client struct {
	*core
	ctx            context.Context
	token, account string
}

func (cl client) get(path string) (object, error) { return cl.json(cl.ctx, path, cl.token, nil) }

func (cl client) permissions() (map[string]bool, error) {
	r, err := cl.get("/api/account")
	if err != nil {
		return nil, err
	}
	p := map[string]bool{}
	for _, v := range array(r["permissions"]) {
		p[str(v)] = true
	}
	return p, nil
}

func adminPermissions(p map[string]bool) bool {
	return p["impersonate"] && p["sysAccountCreate"] && p["sysDomainGet"] && p["sysQueuedMessageGet"]
}

func (cl client) batch(calls ...[]any) ([]object, error) {
	caps := []string{coreCap, mailCap, submitCap, quotaCap, adminCap}
	for _, call := range calls {
		obj(call[1])["accountId"] = cl.account
	}
	r, err := cl.json(cl.ctx, "/jmap/", cl.token, object{"using": caps, "methodCalls": calls})
	if err != nil {
		return nil, err
	}
	results := make([]object, len(calls))
	for _, response := range array(r["methodResponses"]) {
		row := array(response)
		if len(row) != 3 {
			return nil, errCore
		}
		for i, call := range calls {
			if row[2] != call[2] || results[i] != nil {
				continue
			}
			if row[0] == "error" {
				return nil, methodError(obj(row[1]))
			}
			if row[0] != call[0] {
				continue
			}
			results[i] = obj(row[1])
			for _, key := range []string{"notCreated", "notUpdated", "notDestroyed"} {
				for _, failure := range obj(results[i][key]) {
					return nil, methodError(obj(failure))
				}
			}
		}
	}
	for _, item := range results {
		if item == nil {
			return nil, errCore
		}
	}
	return results, nil
}

func methodError(v object) error {
	switch str(v["type"]) {
	case "forbidden", "accountReadOnly", "forbiddenFrom", "forbiddenMailFrom", "forbiddenToSend":
		return errDenied
	case "notFound", "blobNotFound", "accountNotFound":
		return errMissing
	case "overQuota", "tooManyKeywords", "tooManyMailboxes", "tooManyRecipients", "tooLarge", "maxQuotaReached":
		return fault(422, "quota")
	case "stateMismatch", "alreadyExists", "alreadyHasEmail", "mailboxHasEmail", "mailboxHasChild":
		return errConflict
	case "rateLimit", "limit", "tooManyRequests":
		return errLimit
	case "serverFail", "serverUnavailable", "serverPartialFail", "unknownMethod":
		return errCore
	}
	return errInput
}

func (cl client) call(name string, args object) (object, error) {
	r, err := cl.batch([]any{name, args, "a"})
	if err != nil {
		return nil, err
	}
	return r[0], nil
}
func (cl client) singleton(name string) (object, error) {
	r, err := cl.call("x:"+name+"/get", object{"ids": []string{"singleton"}})
	if err != nil {
		return nil, err
	}
	item := first(r["list"])
	if item == nil {
		return nil, errMissing
	}
	return item, nil
}
func (cl client) create(k string, v object) (object, error) {
	r, err := cl.call(k+"/set", object{"create": object{"new": v}})
	if err != nil {
		return nil, err
	}
	item := obj(obj(r["created"])["new"])
	if !idPattern.MatchString(str(item["id"])) {
		return nil, errCore
	}
	return item, nil
}
func (cl client) update(k, id string, v object) error {
	if !idPattern.MatchString(id) {
		return errInput
	}
	_, err := cl.call(k+"/set", object{"update": object{id: v}})
	return err
}
func (cl client) remove(k, id string) error {
	if !idPattern.MatchString(id) {
		return errInput
	}
	r, err := cl.call(k+"/set", object{"destroy": []string{id}})
	if err == nil && !slices.Contains(array(r["destroyed"]), any(id)) {
		return errMissing
	}
	return err
}
