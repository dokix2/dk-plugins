package targets

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dokix2/dk-plugins/plugins/agent/internal/fault"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/items"
	"github.com/dokix2/dk-plugins/plugins/agent/internal/storage"
	wire "github.com/dokix2/dk-plugins/sdk/resourcev1"
)

// Local is the only place that maps a supported target to user paths.
type Local struct {
	Store      storage.Store
	CodexHome  string
	ClaudeHome string
	HasCommand func(string) bool
}

func FromEnvironment() (Local, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || home == "/" {
		return Local{}, fault.Unsafe
	}
	has := func(name string) bool {
		if file, e := exec.LookPath(name); e == nil && filepath.IsAbs(file) {
			return true
		}
		for _, dir := range []string{filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin"} {
			st, e := os.Stat(filepath.Join(dir, name))
			if e == nil && st.Mode().IsRegular() && st.Mode().Perm()&0111 != 0 {
				return true
			}
		}
		return false
	}
	return Local{Store: storage.Store{Home: home}, CodexHome: os.Getenv("CODEX_HOME"), ClaudeHome: os.Getenv("CLAUDE_CONFIG_DIR"), HasCommand: has}, nil
}

func (l Local) folder(override, def string) (string, error) {
	if override == "" {
		return def, nil
	}
	p, err := filepath.Rel(l.Store.Home, override)
	if err != nil || p == "." || p == ".." || strings.HasPrefix(p, "../") || !items.SingleLine(p, 512) {
		return "", fault.Unsafe
	}
	if p != def {
		switch strings.Split(p, "/")[0] {
		case ".agents", ".gemini", ".claude", ".codex":
			return "", fault.Unsafe
		}
	}
	return p, nil
}
func (l Local) path(p payload) (string, error) {
	switch p.Target {
	case "claude":
		dir, err := l.folder(l.ClaudeHome, ".claude")
		if err != nil {
			return "", err
		}
		switch p.Kind {
		case "skill":
			return dir + "/skills/" + p.Name, nil
		case "hook":
			return dir + "/settings.json", nil
		case "mcp":
			if dir != ".claude" {
				return "", fault.Code("custom_claude_mcp_path")
			}
			return ".claude.json", nil
		}
	case "codex":
		dir, err := l.folder(l.CodexHome, ".codex")
		if err != nil {
			return "", err
		}
		switch p.Kind {
		case "skill":
			return dir + "/skills/" + p.Name, nil
		case "hook":
			return dir + "/hooks.json", nil
		case "mcp":
			return dir + "/config.toml", nil
		}
	case "antigravity":
		switch p.Kind {
		case "skill":
			return ".gemini/antigravity-cli/skills/" + p.Name, nil
		case "hook":
			return ".gemini/config/hooks.json", nil
		case "mcp":
			return ".gemini/config/mcp_config.json", nil
		}
	}
	return "", fault.Unsupported
}
func (l Local) conflict(p payload) error {
	if p.Kind != "skill" || p.Target == "claude" {
		return nil
	}
	paths := []string{".agents/skills"}
	if p.Target == "antigravity" {
		paths = append(paths, ".gemini/skills", ".gemini/config/skills")
	}
	for _, root := range paths {
		// Only inspect existence. Never follow or adopt a pre-existing link.
		if _, e := os.Lstat(filepath.Join(l.Store.Home, root, p.Name)); !os.IsNotExist(e) {
			return fault.Code("other_skill_root")
		}
	}
	return nil
}
func (l Local) readiness(p payload) string {
	if l.HasCommand == nil || !l.HasCommand(clients[p.Target].binary) {
		return "target_missing"
	}
	if p.Kind == "hook" && p.Target == "codex" {
		return "trust_required"
	}
	if p.Kind == "mcp" && p.Credential != "" {
		return "local_credential_required"
	}
	if p.Kind == "mcp" && p.Transport == "http" {
		return "authentication_unverified"
	}
	return "reload_may_be_required"
}

type Change struct {
	Observation   wire.Observation
	path          string
	before, after storage.Value
}

func (c Change) Seal(req wire.Request) string {
	return storage.Fingerprint(req.Manager, req.Change, req.Previous, req.Desired, c.Observation, c.before.Digest(), c.after.Digest())
}
func (l Local) Write(c Change) error {
	if c.Observation.Actual == c.Observation.Expected {
		return nil
	}
	return l.Store.Replace(c.path, c.before, c.after)
}

func (l Local) Project(req wire.Request, skill storage.Tree) (Change, error) {
	var c Change
	var prev, next, p payload
	var err error
	if req.Previous != nil {
		if prev, err = parseLink(req.Previous); err != nil {
			return c, err
		}
		p = prev
	}
	if req.Desired != nil {
		if next, err = parseLink(req.Desired); err != nil {
			return c, err
		}
		if req.Previous != nil && prev.key() != next.key() {
			return c, fault.Invalid
		}
		p = next
		if err = l.conflict(p); err != nil && req.Root != "" {
			return c, err
		}
	}
	if c.path, err = l.path(p); err != nil {
		return c, err
	}
	c.Observation.Location = storage.Fingerprint(l.Store.Home, c.path, p.Kind, p.Name)
	c.Observation.Readiness = l.readiness(p)
	if req.Desired != nil && req.Root != "" && c.Observation.Readiness == "target_missing" {
		return c, fault.Unavailable
	}
	if c.before, err = l.Store.Read(c.path, p.Kind == "skill"); err != nil {
		return c, err
	}
	if p.Kind == "skill" {
		c.Observation.Actual = c.before.Digest()
		if req.Desired != nil {
			c.Observation.Expected = next.Tree
			if skill != nil {
				if skill.Digest() != next.Tree {
					return c, fault.Stale
				}
				c.after = storage.Value{Exists: true, Files: skill}
			}
		}
		return c, nil
	}
	var f fragment
	if p.Kind == "mcp" && p.Target == "codex" {
		f, err = tomlMCP(c.before.Data, p.Name, req.Desired, next)
	} else {
		if c.before.Exists && len(c.before.Data) == 0 {
			return c, fault.Format
		}
		f, err = jsonConfig(c.before.Data, p, req, next)
	}
	if err != nil {
		return c, err
	}
	c.Observation.Actual = f.actual
	c.Observation.Expected = f.expected
	c.after = storage.Value{Exists: true, Data: f.body}
	return c, nil
}

type fragment struct {
	actual, expected string
	body             []byte
}

func server(p payload, l *wire.Link) map[string]any {
	if p.Transport == "stdio" {
		cfg := map[string]any{"command": l.Executable, "args": []string{"plugin", "invoke", l.Reference}}
		if p.Target == "claude" {
			cfg["type"] = "stdio"
		}
		return cfg
	}
	switch p.Target {
	case "claude":
		return map[string]any{"type": "http", "url": p.URL}
	case "antigravity":
		return map[string]any{"serverUrl": p.URL}
	default:
		cfg := map[string]any{"url": p.URL}
		if p.Credential != "" {
			cfg["bearer_token_env_var"] = p.credentialEnv()
		}
		return cfg
	}
}
