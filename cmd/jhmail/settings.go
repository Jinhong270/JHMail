package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

func checkPassword(p string) bool {
	return utf8.RuneCountInString(p) >= 12 && len(p) <= 128 && cleanHeader(p, 128) && !strings.HasPrefix(p, "$") && !strings.HasPrefix(p, "{")
}

func (s *server) settings(cl client, v *session, op string, in input, ip string) (object, error) {
	if op == "preferences" {
		r, err := cl.batch([]any{"x:MailRule/get", object{}, "r"}, []any{"x:SafeSender/get", object{}, "s"}, []any{"x:BlockedSender/get", object{}, "b"}, []any{"x:AppPassword/get", object{"properties": []string{"id", "description", "createdAt", "expiresAt"}}, "a"})
		if err != nil {
			return nil, err
		}
		apps := []object{}
		for _, app := range array(r[3]["list"]) {
			apps = append(apps, pick(obj(app), "id", "description", "createdAt", "expiresAt"))
		}
		return object{"rules": r[0]["list"], "safe": r[1]["list"], "blocked": r[2]["list"], "apps": apps}, nil
	}
	if !s.allow("settings:"+v.account, 25, time.Minute) {
		return nil, errLimit
	}
	switch op {
	case "otp-start":
		if v.mfa {
			return nil, errConflict
		}
		key, err := totp.Generate(totp.GenerateOpts{Issuer: "JHMail", AccountName: v.email, SecretSize: 20})
		if err != nil {
			return nil, errCore
		}
		q, err := key.Image(240, 240)
		if err != nil {
			return nil, errCore
		}
		var buf bytes.Buffer
		if png.Encode(&buf, q) != nil {
			return nil, errCore
		}
		v.mu.Lock()
		v.pending = key.URL()
		v.pendingUntil = time.Now().Add(5 * time.Minute)
		v.mu.Unlock()
		return object{"image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), "key": key.Secret()}, nil
	case "otp-enable", "otp-disable", "password":
		if !s.allow("secret:"+v.account, 6, 5*time.Minute) {
			return nil, errLimit
		}
		if len(in.Password) > 512 || in.Password == "" {
			return nil, errInput
		}
		change := object{"currentSecret": in.Password}
		if op == "otp-enable" {
			if v.mfa {
				return nil, errConflict
			}
			v.mu.Lock()
			pending, until := v.pending, v.pendingUntil
			v.mu.Unlock()
			key, err := otp.NewKeyFromURL(pending)
			if err != nil || pending == "" || time.Now().After(until) || !totp.Validate(in.Code, key.Secret()) {
				return nil, fault(400, "badOtp")
			}
			change["otpAuth"] = object{"otpUrl": pending}
		} else {
			if v.mfa {
				if len(in.Code) != 6 {
					return nil, fault(400, "badOtp")
				}
				change["otpAuth/otpCode"] = in.Code
			}
			if op == "otp-disable" {
				if !v.mfa || v.admin {
					return nil, errDenied
				}
				change["otpAuth/otpUrl"] = nil
			} else {
				if !checkPassword(in.NewPassword) || in.NewPassword == in.Password {
					return nil, fault(400, "weak")
				}
				change["secret"] = in.NewPassword
			}
		}
		if err := cl.update("x:AccountPassword", "singleton", change); err != nil {
			s.record("security_failed", v.email, ip)
			return nil, err
		}
		s.record(op, v.email, ip)
		return object{"reauth": true}, nil
	case "app-add":
		if !cleanHeader(in.Name, 70) || strings.TrimSpace(in.Name) == "" || v.admin && !v.mfa {
			return nil, errInput
		}
		if !s.allow("app:"+v.account, 5, 5*time.Minute) {
			return nil, errLimit
		}
		if err := s.recheck(cl, v, in); err != nil {
			return nil, err
		}
		p, err := cl.permissions()
		if err != nil {
			return nil, err
		}
		perms := object{}
		for k := range p {
			if k == "authenticate" || k == "emailSend" || k == "emailReceive" || strings.HasPrefix(k, "imap") {
				perms[k] = true
			}
		}
		created, err := cl.create("x:AppPassword", object{"description": in.Name, "permissions": object{"@type": "Replace", "permissions": perms}})
		if err != nil {
			return nil, err
		}
		s.record(op, v.email, ip)
		return pick(created, "secret", "id"), nil
	case "app-remove":
		if err := cl.remove("x:AppPassword", in.ID); err != nil {
			return nil, err
		}
		s.record(op, v.email, ip)
		return object{"ok": true}, nil
	case "rule-add":
		if len(in.Name) > 80 || strings.TrimSpace(in.Name) == "" || !cleanHeader(in.Value, 256) || strings.TrimSpace(in.Value) == "" {
			return nil, errInput
		}
		switch in.Field {
		case "From", "To", "Subject", "Body", "AttachmentName":
		default:
			return nil, errInput
		}
		condition := object{"@type": in.Field, "operator": "contains", "values": object{in.Value: true}}
		actions := object{}
		switch in.Action {
		case "move":
			if !idPattern.MatchString(in.Target) {
				return nil, errInput
			}
			actions["moveTo"] = object{in.Target: true}
			actions["stopProcessing"] = true
		case "star":
			actions["addKeywords"] = object{"$flagged": true}
		case "read":
			actions["addKeywords"] = object{"$seen": true}
		default:
			return nil, errInput
		}
		r, err := cl.create("x:MailRule", object{"name": in.Name, "isEnabled": true, "position": 0, "conditions": object{"matchAll": object{"0": condition}}, "actions": actions})
		return pick(r, "id"), err
	case "rule-toggle":
		return object{"ok": true}, cl.update("x:MailRule", in.ID, object{"isEnabled": in.Enabled})
	case "rule-remove":
		return object{"ok": true}, cl.remove("x:MailRule", in.ID)
	case "sender-add", "sender-remove":
		k := "x:BlockedSender"
		if in.Action == "safe" {
			k = "x:SafeSender"
		} else if in.Action != "blocked" {
			return nil, errInput
		}
		if op == "sender-remove" {
			return object{"ok": true}, cl.remove(k, in.ID)
		}
		addr := strings.ToLower(strings.TrimSpace(in.Address))
		if !validEmail(addr) {
			return nil, fault(400, "address")
		}
		return cl.create(k, object{"address": addr})
	}
	return nil, errMissing
}

func (s *server) recheck(cl client, v *session, in input) error {
	if len(in.Password) > 512 || in.Password == "" || v.mfa && len(in.Code) != 6 {
		return errInput
	}
	tokens, err := s.authorize(cl.ctx, v.email, in.Password, in.Code)
	if err != nil {
		return fault(403, "confirmFailed")
	}
	s.revoke(cl.ctx, str(tokens["refresh_token"]))
	if v.mfa && !s.consumeCode(v.email, in.Code) {
		return fault(403, "newCode")
	}
	return nil
}
