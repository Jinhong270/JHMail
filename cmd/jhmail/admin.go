package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var accountFields = []string{"id", "name", "domainId", "emailAddress", "description", "roles", "quotas", "aliases", "usedDiskQuota", "@type"}
var domainFields = []string{"id", "name", "enable", "dnsZoneFile"}

func (s *server) overview(cl client) (object, error) {
	r, err := cl.batch(
		[]any{"x:Account/get", object{"properties": accountFields}, "a"},
		[]any{"x:Domain/get", object{"properties": domainFields}, "d"},
		[]any{"x:SpamSettings/get", object{"ids": []string{"singleton"}, "properties": []string{"scoreSpam", "scoreReject", "enable"}}, "s"},
		[]any{"x:SpamDnsblServer/get", object{"properties": []string{"name", "enable", "id"}}, "b"},
		[]any{"x:QueuedMessage/query", object{"limit": 100, "calculateTotal": true}, "q"},
		[]any{"x:Log/get", object{"properties": []string{"timestamp", "level", "event"}}, "l"},
		[]any{"x:SystemSettings/get", object{"ids": []string{"singleton"}, "properties": []string{"defaultHostname", "defaultDomainId"}}, "h"},
	)
	if err != nil {
		return nil, err
	}
	var users, domains, logs []object
	for _, item := range array(r[0]["list"]) {
		a := obj(item)
		if a["@type"] != "User" {
			continue
		}
		u := pick(a, accountFields...)
		u["primary"] = a["name"] == "admin" && a["domainId"] == first(r[6]["list"])["defaultDomainId"]
		users = append(users, u)
	}
	for _, item := range array(r[1]["list"]) {
		d := obj(item)
		z := str(d["dnsZoneFile"])
		keys := []string{}
		inKey := false
		for _, line := range strings.Split(z, "\n") {
			if strings.Contains(line, "._domainkey.") {
				inKey = strings.Contains(line, "(")
				keys = append(keys, line)
			} else if inKey && (strings.HasPrefix(strings.TrimSpace(line), "\"") || strings.TrimSpace(line) == ")") {
				keys = append(keys, line)
				inKey = !strings.HasSuffix(strings.TrimSpace(line), ")")
			} else {
				inKey = false
			}
		}
		domain := pick(d, "id", "name", "enable")
		domain["dkim"] = strings.Join(keys, "\n")
		domains = append(domains, domain)
	}
	for _, item := range array(r[5]["list"]) {
		logs = append(logs, pick(obj(item), "timestamp", "level", "event"))
		if len(logs) == 50 {
			break
		}
	}
	dnsbl := 0
	for _, item := range array(r[3]["list"]) {
		if obj(item)["enable"] == true {
			dnsbl++
		}
	}
	q := array(r[4]["ids"])
	var queue []object
	if len(q) > 0 {
		items, err := cl.call("x:QueuedMessage/get", object{"ids": q})
		if err != nil {
			return nil, err
		}
		for _, item := range array(items["list"]) {
			m := obj(item)
			entry := pick(m, "id", "returnPath", "createdAt", "nextRetry", "size")
			recipients := object{}
			for addr, v := range obj(m["recipients"]) {
				rc := obj(v)
				recipients[addr] = object{"status": obj(rc["status"])["@type"], "retry": rc["retryCount"]}
			}
			entry["recipients"] = recipients
			queue = append(queue, entry)
		}
	}
	sessions, requests := s.busy()
	var st syscall.Statfs_t
	disk := object{}
	if syscall.Statfs(s.dir, &st) == nil {
		disk = object{"bytes": uint64(st.Blocks) * uint64(st.Bsize), "free": uint64(st.Bavail) * uint64(st.Bsize)}
	}
	return object{"users": users, "domains": domains, "spam": pick(first(r[2]["list"]), "enable", "scoreSpam", "scoreReject"), "dnsbl": dnsbl,
		"queue": queue, "queued": r[4]["total"], "audit": s.events(), "logs": logs, "system": pick(first(r[6]["list"]), "defaultHostname", "defaultDomainId"),
		"disk": disk, "sessions": sessions, "requests": requests}, nil
}

func (cl client) addDKIM(id string) error {
	if !idPattern.MatchString(id) {
		return errInput
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return errCore
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return errCore
	}
	text := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})
	_, err = cl.create("x:DkimSignature", object{"@type": "Dkim1RsaSha256", "domainId": id, "selector": "jh" + time.Now().UTC().Format("20060102"), "privateKey": object{"@type": "Text", "secret": string(text)}})
	return err
}

func accountAliases(in input, domainID string) (object, error) {
	aliases := object{}
	if len(in.Aliases) > 40 {
		return nil, errInput
	}
	for i, name := range in.Aliases {
		name = strings.ToLower(strings.TrimSpace(name))
		if !localPattern.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
			return nil, errInput
		}
		aliases[strconv.Itoa(i)] = object{"name": name, "domainId": domainID, "enable": true}
	}
	return aliases, nil
}

func (s *server) admin(cl client, v *session, op string, in input) (object, error) {
	if op == "admin-get" {
		return s.overview(cl)
	}
	if !s.allow("admin:"+v.account, 30, time.Minute) {
		return nil, errLimit
	}
	switch op {
	case "admin-domain":
		d := domainASCII(in.Domain)
		if d == "" || !s.allow("dkim:"+v.account, 5, time.Minute) {
			return nil, errInput
		}
		domain, err := cl.create("x:Domain", object{"name": d, "enable": true, "dkimManagement": object{"@type": "Manual"}, "dnsManagement": object{"@type": "Manual"}, "certificateManagement": object{"@type": "Manual"}, "allowRelaying": false})
		if err != nil {
			return nil, err
		}
		id := str(domain["id"])
		if err = cl.addDKIM(id); err != nil {
			cl.remove("x:Domain", id)
			return nil, err
		}
		return object{"id": id}, nil
	case "admin-domain-toggle":
		sys, err := cl.singleton("SystemSettings")
		if err != nil {
			return nil, err
		}
		if in.ID == sys["defaultDomainId"] || strings.HasSuffix(v.email, "@"+in.Domain) {
			return nil, errDenied
		}
		d, err := cl.call("x:Domain/get", object{"ids": []string{in.ID}, "properties": []string{"name"}})
		if err != nil {
			return nil, err
		}
		if first(d["list"]) == nil || strings.HasSuffix(v.email, "@"+str(first(d["list"])["name"])) {
			return nil, errDenied
		}
		return object{"ok": true}, cl.update("x:Domain", in.ID, object{"enable": in.Enabled})
	case "admin-policy":
		if in.Spam < 1 || in.Spam > 20 || in.Reject != 0 && (in.Reject < in.Spam+2 || in.Reject > 100) {
			return nil, errInput
		}
		if err := cl.update("x:SpamSettings", "singleton", object{"enable": true, "scoreSpam": in.Spam, "scoreReject": in.Reject, "scoreDiscard": 0}); err != nil {
			return nil, err
		}
		if _, err := cl.create("x:Action", object{"@type": "ReloadSettings"}); err != nil {
			return nil, fault(502, "reloadFailed")
		}
		return object{"ok": true}, nil
	case "admin-retry":
		return object{"ok": true}, cl.update("x:QueuedMessage", in.ID, object{"nextRetry": time.Now().UTC().Format(time.RFC3339)})
	case "admin-create", "admin-edit", "admin-reset", "admin-delete":
	default:
		return nil, errMissing
	}
	var previous object
	if op != "admin-create" {
		if !idPattern.MatchString(in.ID) {
			return nil, errInput
		}
		r, err := cl.call("x:Account/get", object{"ids": []string{in.ID}, "properties": accountFields})
		if err != nil {
			return nil, err
		}
		previous = first(r["list"])
		if previous == nil || previous["@type"] != "User" {
			return nil, errMissing
		}
		isAdmin := obj(previous["roles"])["@type"] == "Admin"
		if in.ID == v.account && (op != "admin-edit" || !in.Admin) || isAdmin && op == "admin-reset" {
			return nil, errDenied
		}
		if previous["name"] == "admin" && (op == "admin-delete" || op == "admin-edit" && !in.Admin) {
			sys, err := cl.singleton("SystemSettings")
			if err != nil {
				return nil, err
			}
			if previous["domainId"] == sys["defaultDomainId"] {
				return nil, errDenied
			}
		}
		if op == "admin-delete" {
			if !strings.EqualFold(in.Address, str(previous["emailAddress"])) {
				return nil, errInput
			}
			if err := cl.remove("x:Account", in.ID); err != nil {
				return nil, err
			}
			s.invalidate(in.ID)
			return object{"ok": true}, nil
		}
		in.Domain = str(previous["domainId"])
	}
	change := object{}
	if op == "admin-create" || op == "admin-reset" {
		if !checkPassword(in.NewPassword) {
			return nil, fault(400, "weak")
		}
		change["credentials"] = object{"0": object{"@type": "Password", "secret": in.NewPassword}}
	}
	if op != "admin-reset" {
		if in.Quota < 1 || in.Quota > 1048576 || !idPattern.MatchString(in.Domain) || !cleanHeader(in.Description, 100) {
			return nil, errInput
		}
		if previous != nil && num(previous["usedDiskQuota"]) > float64(int64(in.Quota)<<20) {
			return nil, fault(422, "quota")
		}
		if in.Admin {
			change["roles"] = object{"@type": "Admin"}
		} else {
			change["roles"] = object{"@type": "User"}
		}
		change["description"] = strings.TrimSpace(in.Description)
		change["quotas"] = object{"maxDiskQuota": int64(in.Quota) << 20}
		aliases, err := accountAliases(in, in.Domain)
		if err != nil {
			return nil, err
		}
		change["aliases"] = aliases
	}
	if op == "admin-create" {
		name := strings.ToLower(strings.TrimSpace(in.Name))
		if !localPattern.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
			return nil, errInput
		}
		change["@type"] = "User"
		change["name"] = name
		change["domainId"] = in.Domain
		r, err := cl.create("x:Account", change)
		return pick(r, "id"), err
	}
	if err := cl.update("x:Account", in.ID, change); err != nil {
		return nil, err
	}
	if op == "admin-reset" || obj(previous["roles"])["@type"] != obj(change["roles"])["@type"] {
		s.invalidate(in.ID)
	}
	return object{"ok": true}, nil
}
