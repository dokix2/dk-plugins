package storage

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareBeforePublish(t *testing.T) {
	s := Store{Home: t.TempDir()}
	name := ".client/settings.json"
	path := filepath.Join(s.Home, name)
	one := Value{Exists: true, Data: []byte("first")}
	two := Value{Exists: true, Data: []byte("second")}
	if err := s.Replace(name, Value{}, one); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	first, e := s.Read(name, false)
	if e != nil {
		t.Fatal(e)
	}
	// A replacement with even the same bytes must not be claimed.
	next := path + ".other"
	if e = os.WriteFile(next, one.Data, 0640); e != nil {
		t.Fatal(e)
	}
	// Set the fixture's actual mode independently of the invoking shell's umask.
	if e = os.Chmod(next, 0640); e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(next, path); e != nil {
		t.Fatal(e)
	}
	if s.Replace(name, first, two) == nil {
		t.Fatal("stale inode")
	}
	now, e := s.Read(name, false)
	if e != nil || now.Digest() != one.Digest() {
		t.Fatal("replacement lost", e)
	}
	if err := s.Replace(name, now, two); err != nil {
		t.Fatal(err)
	}
	last, e := s.Read(name, false)
	if e != nil || last.info.Mode().Perm() != 0640 || last.Digest() != two.Digest() {
		t.Fatal(last, e)
	}
	files, _ := os.ReadDir(filepath.Dir(path))
	if len(files) != 1 {
		t.Fatalf("unexpected files %v", files)
	}
}

func TestSkillExchangeAndNoLinks(t *testing.T) {
	s := Store{Home: t.TempDir()}
	name := ".client/skills/brief"
	path := filepath.Join(s.Home, name)
	one := Value{Exists: true, Files: Tree{"SKILL.md": []byte("one"), "references/guide.md": []byte("guide")}}
	two := Value{Exists: true, Files: Tree{"SKILL.md": []byte("two")}}
	if e := s.Replace(name, Value{}, one); e != nil {
		t.Fatal(e)
	}
	first, e := s.Read(name, true)
	if e != nil || first.Digest() != one.Digest() {
		t.Fatal(e)
	}
	if e = s.Replace(name, first, two); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(path, "references")); !os.IsNotExist(e) {
		t.Fatal("orphaned directory")
	}
	last, e := s.Read(name, true)
	if e != nil {
		t.Fatal(e)
	}
	extra := filepath.Join(path, "mine.txt")
	if e = os.WriteFile(extra, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = s.Replace(name, last, Value{}); e == nil {
		t.Fatal("removed user data")
	}
	if e = os.Remove(extra); e != nil {
		t.Fatal(e)
	}
	if e = s.Replace(name, last, Value{}); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"..", "../../data", "/tmp/other", "a/../b", "empty//name", "dir/./x"} {
		if _, e := s.Read(v, false); e == nil {
			t.Errorf("allowed %s", v)
		}
	}
	if e = os.Symlink(t.TempDir(), path); e != nil {
		t.Fatal(e)
	}
	if e = s.Replace(name, Value{}, two); e == nil {
		t.Fatal("followed symlink")
	}
	if _, e = s.Read(name, true); e == nil {
		t.Fatal("accepted final symlink")
	}
	if _, e = s.Read(name+"/foo", false); e == nil {
		t.Fatal("accepted parent symlink")
	}
}

func TestHardlinksAndMode(t *testing.T) {
	s := Store{Home: t.TempDir()}
	raw := filepath.Join(s.Home, "one")
	if e := os.WriteFile(raw, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Link(raw, raw+"-copy"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Read("one", false); e == nil {
		t.Fatal("accepted hardlink")
	}
	if e := os.Remove(raw + "-copy"); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(raw, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Read("one", false); e == nil {
		t.Fatal("executable accepted")
	}
	if e := filepath.WalkDir(s.Home, func(s string, d fs.DirEntry, e error) error {
		if strings.Contains(d.Name(), ".dk-agent-") {
			t.Fatalf("leftover %s", d.Name())
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
