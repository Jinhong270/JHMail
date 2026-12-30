package main

import (
	"mime"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

type fileRef struct {
	BlobID, Name, Type string
	Size               int64
	Index              int
	Risk               bool
}

var labelPattern = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var localPattern = regexp.MustCompile("^[a-z0-9][a-z0-9._+-]{0,63}$")

func domainASCII(name string) string {
	an, err := idna.Lookup.ToASCII(strings.ToLower(strings.TrimSpace(name)))
	if err != nil || len(an) > 253 || !strings.Contains(an, ".") {
		return ""
	}
	labels := strings.Split(an, ".")
	for _, l := range labels {
		if !labelPattern.MatchString(l) {
			return ""
		}
	}
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return ""
	}
	return an
}

func cleanHeader(value string, size int) bool {
	return len(value) <= size && utf8.ValidString(value) && strings.IndexFunc(value, unicode.IsControl) < 0
}

func validEmail(addr string) bool {
	if len(addr) > 254 || !cleanHeader(addr, 254) {
		return false
	}
	a, err := mail.ParseAddress(addr)
	if err != nil || a.Address != addr || a.Name != "" {
		return false
	}
	local, domain, ok := strings.Cut(addr, "@")
	return ok && len(local) > 0 && len(local) <= 64 && domainASCII(domain) != ""
}

func addresses(line string) ([]object, error) {
	list := []object{}
	if strings.TrimSpace(line) == "" {
		return list, nil
	}
	if !cleanHeader(line, 4096) {
		return nil, errInput
	}
	parsed, err := mail.ParseAddressList(line)
	if err != nil {
		return nil, fault(400, "address")
	}
	for _, a := range parsed {
		if !validEmail(a.Address) || !cleanHeader(a.Name, 200) {
			return nil, fault(400, "address")
		}
		local, domain, _ := strings.Cut(a.Address, "@")
		list = append(list, object{"name": a.Name, "email": local + "@" + domainASCII(domain)})
	}
	return list, nil
}

func (s *server) reserveRecipients(id string, count int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var hits []time.Time
	recent := 0
	for _, t := range s.sendHits[id] {
		if now.Sub(t) < time.Hour {
			hits = append(hits, t)
		}
		if now.Sub(t) < time.Minute {
			recent++
		}
	}
	if len(hits)+count > 80 || recent+count > 25 {
		return false
	}
	for range count {
		hits = append(hits, now)
	}
	s.sendHits[id] = hits
	return true
}

func (s *server) compose(cl client, v *session, in input, send bool, ip string) (object, error) {
	if len(in.Text) > 384<<10 {
		return nil, fault(413, "tooBig")
	}
	if !cleanHeader(in.Subject, 900) || len(in.Files) > 20 || !idPattern.MatchString(in.From) {
		return nil, errInput
	}
	roles, _, err := cl.boxes()
	if err != nil {
		return nil, err
	}
	if roles["drafts"] == "" || roles["sent"] == "" {
		return nil, errMissing
	}
	identities, err := cl.call("Identity/get", object{"ids": []string{in.From}, "properties": []string{"name", "email"}})
	if err != nil {
		return nil, err
	}
	from := first(identities["list"])
	if from == nil {
		return nil, errDenied
	}
	e := object{
		"mailboxIds": object{roles["drafts"]: true}, "keywords": object{"$draft": true, "$seen": true},
		"from": []object{pick(from, "name", "email")}, "subject": in.Subject,
		"textBody": []object{{"partId": "1", "type": "text/plain"}}, "bodyValues": object{"1": object{"value": in.Text}},
	}
	count := 0
	for field, line := range map[string]string{"to": in.To, "cc": in.Cc, "bcc": in.Bcc} {
		a, err := addresses(line)
		if err != nil {
			return nil, err
		}
		count += len(a)
		if len(a) > 0 {
			e[field] = a
		}
	}
	if count > 20 || send && count == 0 {
		return nil, fault(400, "address")
	}
	if in.ReplyID != "" {
		parent, err := cl.one(in.ReplyID, []string{"messageId", "references"}, false)
		if err != nil {
			return nil, err
		}
		if ids := array(parent["messageId"]); len(ids) > 0 {
			refs := array(parent["references"])
			if len(refs) > 24 {
				refs = refs[len(refs)-24:]
			}
			e["inReplyTo"] = ids
			e["references"] = append(refs, ids...)
		}
	}
	if len(in.Files) > 0 {
		var total int64
		var files []object
		for _, f := range in.Files {
			if !blobPattern.MatchString(f.BlobID) || f.Size < 0 || f.Size > maxFile || len(f.Name) > 600 {
				return nil, errInput
			}
			total += f.Size
			mt, _, err := mime.ParseMediaType(f.Type)
			if err != nil || !strings.Contains(mt, "/") || strings.HasPrefix(mt, "multipart/") || strings.HasPrefix(mt, "message/") {
				mt = "application/octet-stream"
			}
			if dangerous(f.Name, mt) {
				return nil, fault(422, "riskyFile")
			}
			files = append(files, object{"blobId": f.BlobID, "name": safeName(f.Name), "type": mt, "disposition": "attachment"})
		}
		if total > maxFile {
			return nil, fault(413, "tooBig")
		}
		e["attachments"] = files
	}
	if in.DraftID != "" {
		draft, err := cl.one(in.DraftID, []string{"keywords", "mailboxIds"}, false)
		if err != nil {
			return nil, err
		}
		if obj(draft["keywords"])["$draft"] != true || obj(draft["mailboxIds"])[roles["drafts"]] != true {
			return nil, errDenied
		}
	}
	if send && !s.reserveRecipients(v.account, count) {
		s.record("send_limited", v.email, ip)
		return nil, errLimit
	}
	draft, err := cl.create("Email", e)
	if err != nil {
		return nil, err
	}
	id := str(draft["id"])
	if in.DraftID != "" {
		if err = cl.remove("Email", in.DraftID); err != nil {
			s.record("draft_cleanup_failed", v.email, ip)
		}
	}
	if !send {
		return object{"id": id}, nil
	}
	res, err := cl.call("EmailSubmission/set", object{
		"create":               object{"send": object{"identityId": in.From, "emailId": id}},
		"onSuccessUpdateEmail": object{"#send": object{"mailboxIds": object{roles["sent"]: true}, "keywords": object{"$seen": true}}},
	})
	if err != nil {
		s.record("submit_failed", v.email, ip)
		return object{"id": id, "submitted": false, "reason": err.Error()}, nil
	}
	if in.ReplyID != "" {
		cl.update("Email", in.ReplyID, object{"keywords/$answered": true})
	}
	s.record("submit", v.email, ip)
	return object{"id": id, "submitted": true, "submission": obj(obj(res["created"])["send"])["id"]}, nil
}
