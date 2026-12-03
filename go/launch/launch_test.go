package launch

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionMatchesFlixToml(t *testing.T) {
	r := &run{home: filepath.Join("..", "..")}
	if got := r.homeVersion(); got != Version {
		t.Fatalf("flix.toml の version は %q、launch.Version は %q", got, Version)
	}
}

func TestSocketNameFixture(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "test", "resident", "socket-name.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if got := socketName(cols[0], cols[1]); got != cols[2] {
			t.Errorf("%s: %s、期待は %s", cols[0], got, cols[2])
		}
		n++
	}
	if n == 0 {
		t.Fatal("socket-name.txt に例が無い")
	}
}

func TestCacheDir(t *testing.T) {
	cases := []struct {
		goos string
		env  []string
		want string
	}{
		{"darwin", []string{"HOME=/u", "XDG_CACHE_HOME=/x"}, "/u/Library/Caches/flixlint"},
		{"linux", []string{"HOME=/u", "XDG_CACHE_HOME=/x"}, "/x/flixlint"},
		{"linux", []string{"HOME=/u", "XDG_CACHE_HOME="}, "/u/.cache/flixlint"},
		{"windows", []string{"HOME=/u", "LOCALAPPDATA=C:\\L"}, "C:\\L/flixlint"},
		{"windows", []string{"HOME=/u", "LOCALAPPDATA="}, "/u/AppData/Local/flixlint"},
	}
	for _, c := range cases {
		if got := cacheDir(c.goos, newEnv(c.env)); got != c.want {
			t.Errorf("%s %v: %s、期待は %s", c.goos, c.env, got, c.want)
		}
	}
}

func TestClasspathWindowsKeepsDriveColon(t *testing.T) {
	if got := classpath("windows", `C:\a b\flix.jar`, `C:\x\shim.jar`); got != `C:\a b\flix.jar;C:\x\shim.jar` {
		t.Fatal(got)
	}
}

func TestRulesModule(t *testing.T) {
	cases := map[string]string{
		"mod A { }\n":                         "A",
		"// x\n  pub mod A.B {\n":             "A.B",
		"/*\n mod Comment\n*/\nmod Real {}\n": "Comment",
		"\t mod  X_1 {}\n":                    "X_1",
		"def f(): Int32 = 1\n":                "",
		"module Foo\nmod Bar {}\n":            "Bar",
	}
	dir := t.TempDir()
	for src, want := range cases {
		p := filepath.Join(dir, "r.flix")
		os.WriteFile(p, []byte(src), 0o644)
		if got, _ := rulesModule(p); got != want {
			t.Errorf("%q: %q、期待は %q", src, got, want)
		}
	}
}

func TestCompileErrorsReplacesRulesLiterally(t *testing.T) {
	got := compileErrors("Downloading x\r\n  [1/2]\nerror in src/Rules.flix:3\n\n", "a&b@/rules.flix")
	if len(got) != 1 || got[0] != "error in a&b@/rules.flix:3" {
		t.Fatalf("%q", got)
	}
}

func TestFlixFilesSkipsDotFiles(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"b.flix", "A.flix", ".x.flix", "c.txt"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
	}
	got, _ := flixFiles(dir)
	if strings.Join(got, ",") != "A.flix,b.flix" {
		t.Fatal(got)
	}
}

// 偽の java の下で流す、bash と違えた所（計画 §3.3）。
func deviation(t *testing.T, s scenario, mutate func(w *world, env []string) []string) (*world, result) {
	t.Helper()
	w := newWorld(t, s)
	env := w.environ(s)
	if mutate != nil {
		env = mutate(w, env)
	}
	return w, w.runGo(s, env)
}

func TestMissingValueIsUsageError(t *testing.T) {
	_, r := deviation(t, scenario{name: "x", args: []string{"--flix-jar", "@JAR", "--rules"}}, nil)
	if r.code != 4 || r.stderr != "flixlint: --rules needs a value\n" {
		t.Fatalf("%d %q", r.code, r.stderr)
	}
}

func TestNoJavaIsEnvironmentError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PATH の作りが違う")
	}
	_, r := deviation(t, scenario{name: "x", args: spansArgs}, func(w *world, env []string) []string {
		os.Remove(filepath.Join(w.bin, "java"))
		return append(env, "PATH="+w.bin)
	})
	if r.code != 4 || !strings.Contains(r.stderr, "flixlint: cannot run java: not found on PATH\n") {
		t.Fatalf("%d %q", r.code, r.stderr)
	}
}

func TestHomeVersionMismatchStops(t *testing.T) {
	_, r := deviation(t, scenario{name: "x", args: spansArgs, codes: "0"}, func(w *world, env []string) []string {
		os.WriteFile(filepath.Join(w.home, "flix.toml"), []byte("version = \"0.0.1\"\n"), 0o644)
		return env
	})
	if r.code != 4 || !strings.Contains(r.stderr, `are version "0.0.1" but this launcher is `+Version) {
		t.Fatalf("%d %q", r.code, r.stderr)
	}
}

func TestVersionDoesNotNeedMatchingHome(t *testing.T) {
	var out bytes.Buffer
	code := Run(context.Background(), Options{Home: t.TempDir(), Stdout: &out}, []string{"--version"})
	if code != 0 || out.String() != "flixlint \n" {
		t.Fatalf("%d %q", code, out.String())
	}
}

// Dir を今の所と違えても、Go が書くファイルは Dir の下にでき、今の所には何もできない。
func TestRelativePathsResolveFromDir(t *testing.T) {
	s := scenario{name: "x", args: lintArgs, codes: "0"}
	w, r := deviation(t, s, nil)
	if r.code != 0 {
		t.Fatalf("%d %s", r.code, r.stderr)
	}
	if !exists(filepath.Join(w.proj, "b", "engine", "src", "Main.flix")) {
		t.Fatal("Dir の下に engine の src が無い")
	}
	if exists("b") || exists("h") {
		t.Fatal("今の所に build ディレクトリか cache ができた")
	}
}

func TestLookPathUsesEnviron(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("実行ビットが無い")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "tool")
	os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	if got := newEnv([]string{"PATH=" + dir}).lookPath("tool"); got != p {
		t.Fatal(got)
	}
	if got := newEnv([]string{"PATH=/nonexistent"}).lookPath("tool"); got != "" {
		t.Fatal(got)
	}
}
