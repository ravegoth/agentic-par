package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestShort(t *testing.T) {
	if got := short("  a \n b  ", 10); got != "a b" {
		t.Fatalf("whitespace not collapsed: %q", got)
	}
	long := strings.Repeat("ș", 300)
	got := short(long, 40)
	if !strings.Contains(got, " … ") || len([]rune(got)) > 40 {
		t.Fatalf("bad cut: %d runes", len([]rune(got)))
	}
	for _, r := range got {
		if r == '\uFFFD' {
			t.Fatal("cut inside a UTF-8 character")
		}
	}
}

func TestSplitShell(t *testing.T) {
	cases := []struct{ in, shell, cmd string }{
		{"echo hi", "bash", "echo hi"},
		{"pwsh: Get-Date", "pwsh", "Get-Date"},
		{"cmd: dir", "cmd", "dir"},
		{"sh: ls", "sh", "ls"},
		{"pwsh:no-space", "bash", "pwsh:no-space"},
	}
	for _, c := range cases {
		s, cmd := splitShell("bash", c.in)
		if s != c.shell || cmd != c.cmd {
			t.Errorf("splitShell(%q) = %q, %q", c.in, s, cmd)
		}
	}
}

func TestExpandMap(t *testing.T) {
	got := expandMap("wc -l {} # {#}", []string{"a.txt", "b.txt"})
	want := []string{"wc -l a.txt # 1", "wc -l b.txt # 2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	if got := expandMap("echo", []string{"x"}); got[0] != "echo x" {
		t.Fatalf("append mode: %q", got[0])
	}
}

func TestDedupe(t *testing.T) {
	rs := []result{{Out: []string{"same", "a"}}, {Out: []string{"same"}}, {Out: []string{"b"}}}
	common := dedupe(rs)
	if !reflect.DeepEqual(common, []string{"x2: same"}) {
		t.Fatalf("common = %q", common)
	}
	if !reflect.DeepEqual(rs[0].Out, []string{"a"}) || rs[0].Dup != 1 || len(rs[1].Out) != 0 {
		t.Fatalf("jobs not stripped: %+v", rs)
	}
}

func TestParseDag(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(dir, "jobs.txt")
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	jobs, err := parseDag(write("# comment\na: echo A\nb: echo B: with colon\nafter: a\n"))
	if err != nil || len(jobs) != 2 || jobs[1].cmd != "echo B: with colon" || jobs[1].after[0] != "a" {
		t.Fatalf("parse: %v %+v", err, jobs)
	}
	if _, err := parseDag(write("a: x\nafter: nope\n")); err == nil {
		t.Fatal("unknown dependency not reported")
	}
	if _, err := parseDag(write("a: x\na: y\n")); err == nil {
		t.Fatal("duplicate job not reported")
	}
}
