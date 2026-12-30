package main

import (
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

const maxFile = 12 << 20
const maxMail = 18 << 20
const pageSize = 40

var summaryFields = []string{"id", "threadId", "from", "to", "subject", "receivedAt", "sentAt", "hasAttachment", "keywords", "preview", "mailboxIds", "size"}
var folderFields = []string{"id", "name", "parentId", "role", "totalEmails", "unreadEmails", "sortOrder"}

func (cl client) boxes() (map[string]string, []any, error) {
	r, err := cl.call("Mailbox/get", object{"properties": folderFields})
	if err != nil {
		return nil, nil, err
	}
	roles := map[string]string{}
	list := array(r["list"])
	for _, item := range list {
		v := obj(item)
		if role := str(v["role"]); role != "" {
			roles[role] = str(v["id"])
		}
	}
	return roles, list, nil
}

func (cl client) folders() (object, error) {
	roles, list, err := cl.boxes()
	if err != nil {
		return nil, err
	}
	if roles["archive"] == "" {
		_, createErr := cl.create("Mailbox", object{"name": "Archive", "role": "archive", "isSubscribed": true})
		roles, list, err = cl.boxes()
		if err != nil {
			return nil, err
		}
		if roles["archive"] == "" && createErr != nil {
			for _, box := range list {
				if str(obj(box)["role"]) == "" && strings.EqualFold(str(obj(box)["name"]), "Archive") {
					if err = cl.update("Mailbox", str(obj(box)["id"]), object{"role": "archive"}); err != nil {
						return nil, err
					}
					return cl.folders()
				}
			}
			return nil, createErr
		}
	}
	res, err := cl.batch([]any{"Identity/get", object{"properties": []string{"id", "name", "email"}}, "i"}, []any{"Quota/get", object{}, "q"})
	if err != nil {
		return nil, err
	}
	return object{"boxes": list, "identities": res[0]["list"], "quotas": res[1]["list"]}, nil
}

func (cl client) folder(in input) (object, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 100 || strings.ContainsAny(name, "/\r\n\x00") {
		return nil, errInput
	}
	return cl.create("Mailbox", object{"name": name, "isSubscribed": true})
}

func (cl client) messages(in input) (object, error) {
	if in.Offset < 0 || in.Offset > 10000000 || len(in.Query) > 400 {
		return nil, errInput
	}
	filter := object{}
	if in.Flag {
		filter["hasKeyword"] = "$flagged"
	}
	if in.Folder != "" {
		if !idPattern.MatchString(in.Folder) {
			return nil, errInput
		}
		filter["inMailbox"] = in.Folder
	}
	switch in.Action {
	case "unread":
		filter["notKeyword"] = "$seen"
	case "star":
		filter["hasKeyword"] = "$flagged"
	case "files":
		filter["hasAttachment"] = true
	case "":
	default:
		return nil, errInput
	}
	if q := strings.TrimSpace(in.Query); q != "" {
		filter["text"] = q
	}
	q := object{"filter": filter, "sort": []object{{"property": "receivedAt", "isAscending": false}}, "position": in.Offset, "limit": pageSize, "calculateTotal": true}
	get := object{"#ids": object{"resultOf": "q", "name": "Email/query", "path": "/ids"}, "properties": summaryFields}
	res, err := cl.batch([]any{"Email/query", q, "q"}, []any{"Email/get", get, "g"})
	if err != nil {
		return nil, err
	}
	return object{"total": res[0]["total"], "offset": in.Offset, "items": res[1]["list"], "pageSize": pageSize}, nil
}

func (cl client) one(id string, fields []string, body bool) (object, error) {
	if !idPattern.MatchString(id) {
		return nil, errInput
	}
	args := object{"ids": []string{id}, "properties": fields}
	if body {
		args["fetchTextBodyValues"] = true
		args["fetchHTMLBodyValues"] = true
		args["maxBodyValueBytes"] = 384 << 10
	}
	r, err := cl.call("Email/get", args)
	if err != nil {
		return nil, err
	}
	msg := first(r["list"])
	if msg == nil {
		return nil, errMissing
	}
	return msg, nil
}

func (cl client) open(id string) (object, error) {
	fields := append([]string{"cc", "bcc", "replyTo", "textBody", "htmlBody", "bodyValues", "attachments", "header:Authentication-Results:asText", "header:X-Spam-Status:asText"}, summaryFields...)
	m, err := cl.one(id, fields, true)
	if err != nil {
		return nil, err
	}
	r := pick(m, summaryFields...)
	r["cc"] = m["cc"]
	r["bcc"] = m["bcc"]
	r["replyTo"] = m["replyTo"]
	body := func(field string) string {
		var text strings.Builder
		for _, part := range array(m[field]) {
			mimeType := strings.ToLower(str(obj(part)["type"]))
			if field == "htmlBody" && mimeType != "text/html" || field == "textBody" && mimeType == "text/html" {
				continue
			}
			v := obj(obj(m["bodyValues"])[str(obj(part)["partId"])])
			partText := str(v["value"])
			if v["isTruncated"] == true {
				r["truncated"] = true
			}
			if text.Len()+len(partText) > 384<<10 {
				r["truncated"] = true
				break
			}
			if text.Len() > 0 {
				text.WriteString("\n")
			}
			text.WriteString(partText)
		}
		return text.String()
	}
	plain, markup := body("textBody"), body("htmlBody")
	if markup != "" {
		safe, text, remote, risk := filterHTML(markup)
		r["html"] = safe
		r["remote"] = remote
		r["risk"] = risk
		if strings.TrimSpace(plain) == "" {
			plain = text
		}
	}
	r["text"] = plain
	auth := strings.ToLower(str(m["header:Authentication-Results:asText"]))
	if strings.Contains(auth, "dmarc=fail") || strings.Contains(auth, "dkim=fail") || strings.Contains(auth, "spf=fail") {
		r["risk"] = true
	}
	if strings.HasPrefix(strings.ToLower(str(m["header:X-Spam-Status:asText"])), "yes") {
		r["risk"] = true
	}
	parts := []object{}
	for i, v := range array(m["attachments"]) {
		a := obj(v)
		name := safeName(str(a["name"]))
		f := pick(a, "blobId", "size", "type")
		f["name"] = name
		f["index"] = i
		if dangerous(name, str(a["type"])) {
			f["risk"] = true
			r["risk"] = true
		}
		parts = append(parts, f)
	}
	r["files"] = parts
	return r, nil
}

func (cl client) change(in input) error {
	if len(in.IDs) == 0 || len(in.IDs) > 100 {
		return errInput
	}
	change := object{}
	switch in.Action {
	case "seen", "flagged":
		var state any
		if in.Flag {
			state = true
		}
		change["keywords/$"+in.Action] = state
	case "move":
		if !idPattern.MatchString(in.Target) {
			return errInput
		}
		change["mailboxIds"] = object{in.Target: true}
	case "delete":
	default:
		return errInput
	}
	updates := object{}
	for _, id := range in.IDs {
		if !idPattern.MatchString(id) {
			return errInput
		}
		updates[id] = change
	}
	if in.Action == "delete" {
		roles, _, err := cl.boxes()
		if err != nil {
			return err
		}
		r, err := cl.call("Email/get", object{"ids": in.IDs, "properties": []string{"mailboxIds"}})
		if err != nil {
			return err
		}
		if len(array(r["list"])) != len(in.IDs) {
			return errMissing
		}
		for _, item := range array(r["list"]) {
			if obj(obj(item)["mailboxIds"])[roles["trash"]] != true {
				return errDenied
			}
		}
		_, err = cl.call("Email/set", object{"destroy": in.IDs, "ifInState": r["state"]})
		return err
	}
	_, err := cl.call("Email/set", object{"update": updates})
	return err
}

func (cl client) outbox() (object, error) {
	r, err := cl.batch([]any{"EmailSubmission/query", object{"limit": 60, "sort": []object{{"property": "sentAt", "isAscending": false}}}, "q"},
		[]any{"EmailSubmission/get", object{"#ids": object{"resultOf": "q", "name": "EmailSubmission/query", "path": "/ids"}, "properties": []string{"id", "emailId", "sendAt", "deliveryStatus", "undoStatus"}}, "s"})
	if err != nil {
		return nil, err
	}
	list := array(r[1]["list"])
	var ids []string
	for _, v := range list {
		if id := str(obj(v)["emailId"]); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		msgs, err := cl.call("Email/get", object{"ids": ids, "properties": []string{"subject"}})
		if err != nil {
			return nil, err
		}
		subjects := map[string]string{}
		for _, v := range array(msgs["list"]) {
			m := obj(v)
			subjects[str(m["id"])] = str(m["subject"])
		}
		for _, v := range list {
			m := obj(v)
			m["subject"] = subjects[str(m["emailId"])]
		}
	}
	return object{"items": list}, nil
}

func safeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) || strings.ContainsRune("/\\:*?\"<>|", r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .\t")
	if name == "" {
		return "attachment"
	}
	if rs := []rune(name); len(rs) > 130 {
		name = string(rs[:90]) + "…" + string(rs[len(rs)-36:])
	}
	return name
}

func (s *server) upload(w http.ResponseWriter, r *http.Request, cl client) (object, error) {
	if r.ContentLength < 1 || r.ContentLength > maxFile {
		return nil, fault(413, "tooBig")
	}
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		return nil, errLimit
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.Contains(mt, "/") {
		mt = "application/octet-stream"
	}
	res, err := s.request(r.Context(), "/jmap/upload/"+cl.account+"/", cl.token, mt, http.MaxBytesReader(w, r.Body, maxFile), r.ContentLength)
	if err != nil {
		return nil, err
	}
	result, err := readResponse(res, 4096)
	if err != nil {
		return nil, err
	}
	if result["accountId"] != cl.account || !blobPattern.MatchString(str(result["blobId"])) {
		return nil, errCore
	}
	return pick(result, "blobId", "type", "size"), nil
}

func (s *server) download(w http.ResponseWriter, r *http.Request) {
	if src := r.Header.Get("Sec-Fetch-Site"); src != "" && src != "same-origin" {
		http.Error(w, "Forbidden", 403)
		return
	}
	v, err := s.lookup(r)
	if err != nil {
		reply(w, nil, err)
		return
	}
	cl, err := s.connect(r.Context(), v)
	if err != nil {
		reply(w, nil, err)
		return
	}
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		reply(w, nil, errLimit)
		return
	}
	m, err := cl.one(r.PathValue("message"), []string{"attachments", "blobId", "size"}, false)
	if err != nil {
		reply(w, nil, err)
		return
	}
	a := m
	name := "message.eml"
	if r.PathValue("index") != "original" {
		index, err := strconv.Atoi(r.PathValue("index"))
		if err != nil || index < 0 {
			reply(w, nil, errInput)
			return
		}
		files := array(m["attachments"])
		if index >= len(files) {
			reply(w, nil, errMissing)
			return
		}
		a = obj(files[index])
		name = safeName(str(a["name"]))
		if dangerous(name, str(a["type"])) {
			name += ".blocked"
		}
	}
	id := str(a["blobId"])
	if !blobPattern.MatchString(id) || num(a["size"]) > maxMail {
		reply(w, nil, errInput)
		return
	}
	res, err := s.request(r.Context(), "/jmap/download/"+cl.account+"/"+url.PathEscape(id)+"/file", cl.token, "", nil, -1)
	if err != nil {
		reply(w, nil, err)
		return
	}
	defer res.Body.Close()
	if res.ContentLength > maxMail {
		reply(w, nil, fault(413, "tooBig"))
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	if res.ContentLength >= 0 {
		w.Header().Set("Content-Length", sizeLimit(res.ContentLength))
	}
	io.Copy(w, io.LimitReader(res.Body, maxMail))
}
