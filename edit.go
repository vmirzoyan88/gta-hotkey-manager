package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Loc says exactly where one key is written. It is also what the undo history keeps.
type Loc struct {
	File    string `json:"file"`
	Kind    string `json:"kind"` // ini, luau, storebind, cfgstr, jsonnum
	Section string `json:"section,omitempty"`
	Key     string `json:"key,omitempty"`
	Index   int    `json:"index,omitempty"`
	Field   bool   `json:"field,omitempty"`  // only the part before the first |
	Create  bool   `json:"create,omitempty"` // the file may be made if missing
}

var reJust = regexp.MustCompile(`just_pressed\(\s*("(?:[^"\\]|\\.)*")\s*\)`)

func luauHits(b []byte) [][]int {
	var out [][]int
	for _, m := range reJust.FindAllSubmatchIndex(b, -1) {
		ls := bytes.LastIndexByte(b[:m[0]], '\n') + 1
		if bytes.Contains(b[ls:m[0]], []byte("--")) || bytes.HasSuffix(b[:m[0]], []byte("pad_")) {
			continue // a comment, or a controller button
		}
		out = append(out, m)
	}
	return out
}

func iniFind(lines []string, sec, key string) (line, secStart, secEnd int) {
	cur := ""
	line, secStart, secEnd = -1, -1, -1
	if sec == "" {
		secStart = 0
	}
	for i, l := range lines {
		t := strings.TrimSpace(strings.TrimPrefix(l, "\ufeff"))
		if strings.HasPrefix(t, "[") && strings.Contains(t, "]") {
			if strings.EqualFold(cur, sec) && secStart >= 0 && secEnd < 0 {
				secEnd = i
			}
			cur = t[1:strings.Index(t, "]")]
			if strings.EqualFold(cur, sec) && secStart < 0 {
				secStart = i + 1
			}
			continue
		}
		if t == "" || t[0] == ';' || t[0] == '#' || !strings.EqualFold(cur, sec) {
			continue
		}
		if e := strings.Index(t, "="); e > 0 && strings.EqualFold(strings.TrimSpace(t[:e]), key) {
			line = i // the last one wins, as most readers do
		}
	}
	if secStart >= 0 && secEnd < 0 {
		secEnd = len(lines)
	}
	return
}

func getRaw(b []byte, l Loc) (string, bool, error) {
	switch l.Kind {
	case "ini":
		lines := strings.Split(string(b), "\n")
		i, _, _ := iniFind(lines, l.Section, l.Key)
		if i < 0 {
			return "", false, nil
		}
		v := strings.TrimSpace(lines[i][strings.Index(lines[i], "=")+1:])
		if l.Field {
			v, _, _ = strings.Cut(v, "|")
		}
		return v, true, nil
	case "luau":
		h := luauHits(b)
		if l.Index >= len(h) {
			return "", false, errors.New("the script has changed, scan again")
		}
		return string(b[h[l.Index][2]:h[l.Index][3]]), true, nil
	case "storebind":
		top, binds, err := storeBinds(b)
		if err != nil || top == nil {
			return "", false, err
		}
		v, ok := binds[l.Key]
		return strings.TrimSpace(string(v)), ok, nil
	case "cfgstr":
		m := cfgRe(l.Key).FindSubmatchIndex(b)
		if m == nil {
			return "", false, nil
		}
		return string(b[m[4]:m[5]]), true, nil
	case "jsonnum":
		m := jsonNumRe(l.Key).FindSubmatchIndex(b)
		if m == nil {
			return "", false, nil
		}
		return string(b[m[4]:m[5]]), true, nil
	}
	return "", false, fmt.Errorf("unknown place %q", l.Kind)
}

func cfgRe(k string) *regexp.Regexp {
	return regexp.MustCompile(`(["; ])` + regexp.QuoteMeta(k) + `=(\d+)`)
}
func jsonNumRe(k string) *regexp.Regexp {
	return regexp.MustCompile(`("` + regexp.QuoteMeta(k) + `"\s*:\s*)(\d+)`)
}

func storeBinds(b []byte) (map[string]json.RawMessage, map[string]json.RawMessage, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, nil, fmt.Errorf("the mod's saved settings couldn't be read: %w", err)
	}
	binds := map[string]json.RawMessage{}
	if v, ok := top["binds"]; ok {
		if json.Unmarshal(v, &binds) != nil { // an empty Lua table may be saved as []
			binds = map[string]json.RawMessage{}
		}
	}
	return top, binds, nil
}

func setRaw(b []byte, l Loc, raw string, present bool) ([]byte, error) {
	splice := func(from, to int) []byte {
		return append(append(append([]byte{}, b[:from]...), raw...), b[to:]...)
	}
	switch l.Kind {
	case "ini":
		if strings.ContainsAny(raw, "\r\n") {
			return nil, errors.New("bad value")
		}
		nl := ""
		if bytes.Contains(b, []byte("\r\n")) || len(b) == 0 {
			nl = "\r"
		}
		lines := strings.Split(string(b), "\n")
		i, ss, se := iniFind(lines, l.Section, l.Key)
		if i >= 0 {
			if !present {
				lines = append(lines[:i], lines[i+1:]...)
				return []byte(strings.Join(lines, "\n")), nil
			}
			ln := lines[i]
			cr := ""
			if strings.HasSuffix(ln, "\r") {
				cr, ln = "\r", ln[:len(ln)-1]
			}
			e := strings.Index(ln, "=") + 1
			head, rest := ln[:e], ln[e:]
			pad := rest[:len(rest)-len(strings.TrimLeft(rest, " \t"))]
			v := raw
			if l.Field {
				if _, tail, ok := strings.Cut(strings.TrimSpace(rest), "|"); ok {
					v += "|" + tail
				}
			}
			if v != "" && pad == "" && strings.HasSuffix(ln[:e-1], " ") {
				pad = " "
			}
			if v == "" {
				pad = ""
			}
			lines[i] = head + pad + v + cr
			return []byte(strings.Join(lines, "\n")), nil
		}
		if !present {
			return b, nil
		}
		add := l.Key + " = " + raw + nl
		if ss < 0 {
			t := strings.TrimRight(string(b), "\r\n")
			if t != "" {
				t += nl + "\n" + nl + "\n"
			}
			return []byte(t + "[" + l.Section + "]" + nl + "\n" + add + "\n"), nil
		}
		at := se
		for at > ss && strings.TrimSpace(lines[at-1]) == "" {
			at--
		}
		lines = append(lines[:at], append([]string{add}, lines[at:]...)...)
		return []byte(strings.Join(lines, "\n")), nil
	case "luau":
		h := luauHits(b)
		if l.Index >= len(h) {
			return nil, errors.New("the script has changed, scan again")
		}
		return splice(h[l.Index][2], h[l.Index][3]), nil
	case "storebind":
		top, binds, err := storeBinds(b)
		if err != nil {
			return nil, err
		}
		if present {
			binds[l.Key] = json.RawMessage(raw)
		} else {
			delete(binds, l.Key)
		}
		enc := func(v any) ([]byte, error) {
			var o bytes.Buffer
			e := json.NewEncoder(&o)
			e.SetEscapeHTML(false)
			err := e.Encode(v)
			return bytes.TrimRight(o.Bytes(), "\n"), err
		}
		if top["binds"], err = enc(binds); err != nil {
			return nil, err
		}
		return enc(top)
	case "cfgstr", "jsonnum":
		re := cfgRe(l.Key)
		if l.Kind == "jsonnum" {
			re = jsonNumRe(l.Key)
		}
		m := re.FindSubmatchIndex(b)
		if m == nil {
			return nil, errors.New("the setting isn't in the file any more, scan again")
		}
		return splice(m[4], m[5]), nil
	}
	return nil, fmt.Errorf("unknown place %q", l.Kind)
}

// writeFile replaces a file in one step, so a crash never leaves half a file.
func writeFile(path string, b []byte) error {
	tmp := path + ".hkm-tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
