package items

import (
	"bytes"
	"encoding/json"
	"net"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/mod/semver"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
)

var identifier = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
var versionPrefix = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+].*)?$`)
var toolVersion = regexp.MustCompile(`^(latest|v?[0-9]+(\.[0-9]+){0,3}([-+][A-Za-z0-9.-]+)?)$`)
var hosts = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
var event = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

func ID(s string) bool     { return identifier.MatchString(s) }
func Digest(s string) bool { return sha256Hex.MatchString(s) }
func Version(s string) bool {
	return len(s) <= 100 && versionPrefix.MatchString(s) && semver.IsValid("v"+strings.TrimPrefix(s, "v"))
}
func SingleLine(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && strings.IndexFunc(s, func(c rune) bool { return !unicode.IsPrint(c) }) < 0
}

func exactFields(list []byte, keys ...string) bool {
	var records []map[string]json.RawMessage
	if list == nil {
		return true
	}
	if json.Unmarshal(list, &records) != nil {
		return false
	}
	for _, r := range records {
		for _, k := range keys {
			if bytes.Equal(r[k], []byte(`""`)) {
				return false
			}
		}
	}
	return true
}

func validSkill(name string, files storage.Tree) bool {
	for n, b := range files {
		if !utf8.Valid(b) || bytes.ContainsRune(b, 0) {
			return false
		}
		if n == "SKILL.md" {
			continue
		}
		if !strings.HasPrefix(n, "references/") && !strings.HasPrefix(n, "assets/") {
			return false
		}
		switch path.Ext(n) {
		case ".md", ".txt", ".json", ".toml", ".csv":
		default:
			return false
		}
		if !SingleLine(n, 512) || strings.Contains(n, "/.") || strings.EqualFold(path.Base(n), "SKILL.md") {
			return false
		}
	}
	b := strings.ReplaceAll(string(files["SKILL.md"]), "\r\n", "\n")
	rest, ok := strings.CutPrefix(b, "---\n")
	if !ok {
		return false
	}
	head, body, ok := strings.Cut(rest, "\n---\n")
	if !ok || len(head) > 8192 || strings.TrimSpace(body) == "" {
		return false
	}
	// A small portable subset avoids provider-specific executable metadata.
	seen := map[string]bool{}
	for _, line := range strings.Split(head, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		v = strings.TrimSpace(v)
		if !ok || seen[k] || !SingleLine(v, 1024) || v == "" {
			return false
		}
		seen[k] = true
		if strings.HasPrefix(v, `"`) {
			if json.Unmarshal([]byte(v), &v) != nil {
				return false
			}
		} else if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
			v = strings.ReplaceAll(v[1:len(v)-1], "''", "'")
		}
		switch k {
		case "name":
			if v != name {
				return false
			}
		case "description":
			if strings.TrimSpace(v) == "" || !SingleLine(v, 1024) {
				return false
			}
		default:
			return false
		}
	}
	return seen["name"] && seen["description"]
}

func Endpoint(v string) bool {
	if !SingleLine(v, 2048) || !strings.HasPrefix(v, "https://") || strings.ContainsAny(v, "?#@\\ \t{}$") {
		return false
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Fragment != "" || u.ForceQuery || u.RawQuery != "" || !SingleLine(u.Path, 2048) || strings.ContainsAny(u.Path, "?@#\\{}$") {
		return false
	}
	host := u.Hostname()
	if net.ParseIP(host) == nil && (!hosts.MatchString(host) || strings.Contains(host, "..") || strings.HasPrefix(host, ".")) {
		return false
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return false
		}
	}
	return !strings.HasSuffix(u.Host, ":")
}

// Validate the portable shape when authoring. The host still owns the
// registry, the chosen release, source selection and dependency graph.
func validRange(exact, min, before string) bool {
	if exact != "" {
		return Version(exact) && min == "" && before == ""
	}
	return Version(min) && Version(before) && !strings.ContainsAny(min+before, "-+") &&
		semver.Compare("v"+strings.TrimPrefix(min, "v"), "v"+strings.TrimPrefix(before, "v")) < 0
}

func (i Item) validLaunch(section json.RawMessage) bool {
	launch := i.Launch()
	plugins := map[string]bool{}
	tools := map[string]bool{}
	for _, p := range i.Plugins {
		if !ID(p.ID) || p.ID == "agent" || plugins[p.ID] || p.From != "marketplace" || !validRange(p.Exact, p.Min, p.Before) {
			return false
		}
		plugins[p.ID] = true
	}
	for _, t := range i.Tools {
		if !ID(t.Tool) || t.Tool == "dk" || tools[t.Tool] || t.Phase != "run" || len(t.Version) > 100 || t.Version != "" && !toolVersion.MatchString(t.Version) {
			return false
		}
		tools[t.Tool] = true
	}
	if launch == nil {
		return true
	}
	// Empty and absent are different in the wire schema. Check presence
	// before the decoded zero value can hide an ambiguous provider choice.
	var fields struct {
		Launch map[string]json.RawMessage `json:"launch"`
	}
	if json.Unmarshal(section, &fields) != nil || len(fields.Launch) != 2 {
		return false
	}
	if (launch.Plugin == "") == (launch.Tool == "") || !plugins[launch.Plugin] && !tools[launch.Tool] || launch.Args == nil || len(launch.Args) > 64 {
		return false
	}
	for _, arg := range launch.Args {
		if !SingleLine(arg, 1024) {
			return false
		}
	}
	return true
}
