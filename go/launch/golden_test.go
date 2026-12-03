package launch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 偽の java・scala-cli・devbox はこの test の実行ファイル自身（FLIXLINT_FAKE_LOG がある時、TestMain がそちらへ回す）。
// 起こされるたびに 1 行（名前・cwd・argv・FLIXLINT_*）を記録し、FLIXLINT_FAKE_CODES の番号を順に返す。

var (
	captureBash = flag.String("capture-bash", "", "この bash で -bash-script を流して testdata/*.golden を書き直す（段 0 で 1 回だけ）")
	bashScript  = flag.String("bash-script", "", "v0.9.2 の bin/flixlint")
	bashFlixJar = flag.String("bash-flix-jar", "", "v0.9.2 の bin/flix-jar")
)

func TestMain(m *testing.M) {
	if os.Getenv("FLIXLINT_FAKE_LOG") != "" {
		os.Exit(fakeMain())
	}
	os.Exit(m.Run())
}

func fakeMain() int {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	args := os.Args[1:]
	cwd, _ := os.Getwd()
	var envs []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "FLIXLINT_") && !strings.HasPrefix(kv, "FLIXLINT_FAKE_") {
			envs = append(envs, kv)
		}
	}
	sort.Strings(envs)
	line := name + "\t" + cwd + "\t" + strings.Join(args, " ") + "\t" + strings.Join(envs, " ") + "\n"
	logPath := os.Getenv("FLIXLINT_FAKE_LOG")
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "flixlint.Resident server") {
		appendFile(logPath+".server", line)
		return 0
	}
	appendFile(logPath, line)
	n := 0
	if b, err := os.ReadFile(logPath + ".n"); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	os.WriteFile(logPath+".n", []byte(strconv.Itoa(n+1)), 0o644)
	code := 0
	if codes := strings.Fields(os.Getenv("FLIXLINT_FAKE_CODES")); n < len(codes) {
		code, _ = strconv.Atoi(codes[n])
	}
	for i, a := range args {
		if (a == "--engine") && i+1 < len(args) {
			os.WriteFile(filepath.Join(args[i+1], "wanted-hash"), []byte("w\n"), 0o644)
		}
		if a == "-o" && i+1 < len(args) {
			os.WriteFile(args[i+1], []byte("shim"), 0o644)
		}
	}
	if strings.Contains(joined, "build-jar") {
		os.MkdirAll("artifact", 0o755)
		os.WriteFile("artifact/engine.jar", []byte("jar"), 0o644)
		fmt.Print("Resolving deps\n\n  [x] noise\r\n-- Type Error -------------------------------------------------- src/Rules.flix\nFound 1 error\n")
		return code
	}
	fmt.Printf("%s out %d\n", name, code)
	fmt.Fprintf(os.Stderr, "%s err %d\n", name, code)
	return code
}

func appendFile(p, s string) {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	f.WriteString(s)
	f.Close()
}

// scenario は 1 回の呼び出し。args の中の @JAR は flix.jar の絶対パスに替わる。
type scenario struct {
	name    string
	args    []string
	codes   string
	env     []string
	tools   []string // bin に置く偽物（既定 java）
	socket  bool     // 常駐の socket を開いておく
	flixJar bool     // Home に bin/flix-jar を置く（FLIX_JAR を消す）
	devbox  bool     // Home に devbox.json を置く
	noToday bool     // 日付を <TODAY> に
}

var lintArgs = []string{"--flix-jar", "@JAR", "--shim", "shim.jar", "--rules", "rules.flix", "--today", "2026-09-19", "--build-dir", "b", "src"}
var spansArgs = []string{"--flix-jar", "@JAR", "--shim", "shim.jar", "--spans", "out.tsv", "--stage", "resolved", "--build-dir", "b", "src"}

func with(base []string, more ...string) []string {
	return append(append([]string{}, more...), base...)
}

var scenarios = []scenario{
	{name: "version", args: []string{"--version"}},
	{name: "help", args: []string{"-h"}},
	{name: "unknown-option", args: []string{"--rules", "rules.flix", "--bogus", "src"}},
	{name: "socket-name", args: []string{"--socket-name", "/p/game", "flix=0123 shim=4567"}},
	{name: "socket-name-short", args: []string{"--socket-name", "x"}},
	{name: "version-before-error", args: []string{"--stage", "bogus", "--version"}},
	{name: "no-flix-jar", args: []string{"--rules", "rules.flix", "src"}, flixJar: true},
	{name: "no-rules", args: []string{"--flix-jar", "@JAR", "--shim", "shim.jar", "src"}},
	{name: "rules-missing", args: []string{"--flix-jar", "@JAR", "--shim", "shim.jar", "--rules", "nope.flix", "src"}},
	{name: "no-src", args: []string{"--flix-jar", "@JAR", "--shim", "shim.jar", "--rules", "rules.flix"}},
	{name: "bad-stage", args: with(lintArgs, "--stage", "bogus")},
	{name: "limits-missing", args: with(lintArgs, "--limits", "nope.json")},
	{name: "limits-base-alone", args: with(lintArgs, "--limits-base", "limits.json")},
	{name: "limits-base-missing", args: with(lintArgs, "--limits", "limits.json", "--limits-base", "nope.json")},
	{name: "bad-number", args: with(lintArgs, "--heap-mb", "12x")},
	{name: "bad-idle-env", args: lintArgs, env: []string{"FLIXLINT_RESIDENT_IDLE=abc"}},
	{name: "shim-missing", args: []string{"--flix-jar", "@JAR", "--shim", "nope.jar", "--rules", "rules.flix", "src"}},
	{name: "rules-no-mod", args: []string{"--flix-jar", "@JAR", "--shim", "shim.jar", "--rules", "nomod.flix", "--build-dir", "b", "src"}},
	{name: "spans-ok", args: spansArgs, codes: "0"},
	{name: "spans-3", args: spansArgs, codes: "3"},
	{name: "spans-3-pkg", args: with(spansArgs, "--pkg", "x.fpkg", "--jar", "y.jar"), codes: "3"},
	{name: "spans-2", args: spansArgs, codes: "2"},
	{name: "lint-0", args: lintArgs, codes: "0"},
	{name: "lint-1", args: lintArgs, codes: "1"},
	{name: "lint-2", args: lintArgs, codes: "2"},
	{name: "lint-3", args: lintArgs, codes: "3"},
	{name: "lint-4", args: lintArgs, codes: "4"},
	{name: "lint-build-ok", args: lintArgs, codes: "10 0 1"},
	{name: "lint-build-fails", args: lintArgs, codes: "10 1"},
	{name: "lint-settings", args: with(lintArgs, "--limits", "limits.json", "--limits-base", "limits.json", "--held", "--facts-out", "f",
		"--java-opts", "-Xmx1g  -Dx=1", "--project-root", ".", "--offline", "--jar", "y.jar", "--pkg", "x.fpkg", "--stage", "resolved"),
		codes: "0", env: []string{"FLIXLINT_TIMING=1", "FLIXLINT_DUMP_REL=d"}},
	{name: "lint-today-default", args: []string{"--flix-jar", "@JAR", "--shim", "shim.jar", "--rules", "rules.flix", "--build-dir", "b", "src"}, codes: "0", noToday: true},
	{name: "java-opts-env-empty", args: spansArgs, codes: "0", env: []string{"FLIXLINT_JAVA_OPTS="}},
	{name: "java-opts-env", args: spansArgs, codes: "0", env: []string{"FLIXLINT_JAVA_OPTS=-Xss8m"}},
	{name: "resident-start", args: with(lintArgs, "--resident", "--heap-mb", "512", "--idle-minutes", "5", "--timeout", "30"), codes: "0"},
	{name: "resident-env", args: spansArgs, codes: "0", env: []string{"FLIXLINT_RESIDENT=1"}},
	{name: "resident-env-not-1", args: spansArgs, codes: "0", env: []string{"FLIXLINT_RESIDENT=true"}},
	{name: "resident-lost-lint", args: with(lintArgs, "--resident"), codes: "12 0"},
	{name: "socket-lint-0", args: lintArgs, codes: "0", socket: true},
	{name: "socket-lost-twice-lint", args: lintArgs, codes: "12 12 0", socket: true},
	{name: "socket-lost-twice-spans", args: spansArgs, codes: "12 12", socket: true},
	{name: "socket-timeout", args: with(lintArgs, "--timeout", "5"), codes: "13", socket: true},
	{name: "socket-11-lint", args: lintArgs, codes: "11 0", socket: true},
	{name: "stop-no-socket", args: []string{"--resident-stop", "--flix-jar", "@JAR", "--shim", "shim.jar"}},
	{name: "stop-socket", args: []string{"--resident-stop", "--flix-jar", "@JAR", "--shim", "shim.jar"}, codes: "1", socket: true},
	{name: "check-fallback", args: []string{"--check", "--version-file", "v.txt", "--flix-jar", "@JAR", "--shim", "shim.jar"}, codes: "11 1"},
	{name: "check-server", args: []string{"--check", "--flix-jar", "@JAR", "--shim", "shim.jar"}, codes: "0", socket: true},
	{name: "shim-build", args: []string{"--flix-jar", "@JAR", "--spans", "out.tsv", "--build-dir", "b", "src"}, codes: "0 0", tools: []string{"java", "scala-cli"}},
	{name: "shim-build-devbox", args: []string{"--flix-jar", "@JAR", "--spans", "out.tsv", "--build-dir", "b", "src"}, codes: "0 0", tools: []string{"java", "devbox", "scala-cli"}, devbox: true},
	{name: "shim-build-fails", args: []string{"--flix-jar", "@JAR", "--spans", "out.tsv", "--build-dir", "b", "src"}, codes: "1", tools: []string{"java", "scala-cli"}},
	{name: "shim-no-tool", args: []string{"--flix-jar", "@JAR", "--spans", "out.tsv", "--build-dir", "b", "src"}},
}

type world struct {
	t                 *testing.T
	tmp, home, proj   string
	bin, log, flixJar string
}

func newWorld(t *testing.T, s scenario) *world {
	t.Helper()
	// WhyNot: t.TempDir() の長いパスを HOME にしない — 常駐の socket のパスが 100 バイトを超えて常駐の道を通らない。HOME は相対の "h"。
	tmp := t.TempDir()
	w := &world{t: t, tmp: tmp, home: filepath.Join(tmp, "home"), proj: filepath.Join(tmp, "p"), bin: filepath.Join(tmp, "bin"), log: filepath.Join(tmp, "fake.log")}
	w.flixJar = filepath.Join(w.proj, "flix.jar")
	files := map[string]string{
		"home/flix.toml":                 "[package]\nversion = \"" + Version + "\"\nflix = \"0.80.0\"\n",
		"home/src/Flixlint.flix":         "mod Flixlint { }\n",
		"home/src/Flixlint/Engine.flix":  "mod Flixlint.Engine { }\n",
		"home/src/Flixlint/Ast.flix":     "mod Flixlint.Ast { }\n",
		"home/src/Flixlint/.hidden.flix": "broken\n",
		"p/src/A.flix":                   "mod A { pub def f(): Int32 = 1 }\n",
		"p/rules.flix":                   "// rules\n  pub mod MyRules.Arch {\n    pub def rules(): Flixlint.RuleSet = ???\n}\n",
		"p/nomod.flix":                   "def rules(): Int32 = 1\n",
		"p/limits.json":                  "{}\n",
		"p/flix.jar":                     "compiler bytes",
		"p/shim.jar":                     "shim bytes",
	}
	if s.name == "shim-build" || s.name == "shim-build-devbox" || s.name == "shim-build-fails" || s.name == "shim-no-tool" {
		files["home/shim/Facts.scala"] = "object Facts\n"
	}
	if s.devbox {
		files["home/devbox.json"] = "{}\n"
	}
	for p, c := range files {
		full := filepath.Join(tmp, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(w.bin, 0o755)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	tools := s.tools
	if tools == nil {
		tools = []string{"java"}
	}
	for _, tool := range tools {
		dst := filepath.Join(w.bin, tool)
		if runtime.GOOS == "windows" {
			dst += ".exe"
		}
		copyExec(t, self, dst)
	}
	if s.flixJar {
		os.MkdirAll(filepath.Join(w.home, "bin"), 0o755)
		src := *bashFlixJar
		if src == "" {
			src = filepath.Join("..", "..", "bin", "flix-jar")
		}
		copyExec(t, src, filepath.Join(w.home, "bin", "flix-jar"))
	}
	return w
}

func copyExec(t *testing.T, from, to string) {
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o755); err != nil {
		t.Fatal(err)
	}
}

func (w *world) environ(s scenario) []string {
	path := w.bin + string(os.PathListSeparator) + "/usr/bin" + string(os.PathListSeparator) + "/bin"
	e := []string{"PATH=" + path, "HOME=h", "XDG_CACHE_HOME=", "LOCALAPPDATA=", "FLIXLINT_FAKE_LOG=" + w.log, "FLIXLINT_FAKE_CODES=" + s.codes,
		"FLIXLINT_ENGINE_ROOT=" + filepath.Join(w.tmp, "none"), "LC_ALL=C"}
	if runtime.GOOS == "windows" {
		e = append(e, "SystemRoot="+os.Getenv("SystemRoot"))
	}
	return append(e, s.env...)
}

func (w *world) args(s scenario) []string {
	out := make([]string, len(s.args))
	for i, a := range s.args {
		out[i] = strings.ReplaceAll(a, "@JAR", w.flixJar)
	}
	return out
}

// openSocket は、この呼び出しが見る常駐の socket を開いておく（中の server は偽の java の client が演じる）。
func (w *world) openSocket(env []string) func() {
	e := newEnv(env)
	r := &run{env: e, dir: w.proj}
	r.flixJar, r.shim = w.flixJar, "shim.jar"
	r.cache = cacheDir(runtime.GOOS, e)
	root, _ := filepath.EvalSymlinks(w.proj)
	h1, _ := fileSum(w.flixJar)
	h2, _ := fileSum(filepath.Join(w.proj, "shim.jar"))
	sock := filepath.Join(w.proj, r.cache, socketName(root, "flix="+h1+" shim="+h2)+".sock")
	os.MkdirAll(filepath.Dir(sock), 0o755)
	// net.Listen は相対パスでも良いが、長さの上限はバイトで数える。cwd に依らないよう、短い相対パスで開く。
	old, _ := os.Getwd()
	os.Chdir(w.proj)
	l, err := net.Listen("unix", filepath.Join(r.cache, filepath.Base(sock)))
	os.Chdir(old)
	if err != nil {
		w.t.Fatal(err)
	}
	return func() { l.Close() }
}

func fileSum(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

type result struct {
	code           int
	stdout, stderr string
}

func (w *world) runGo(s scenario, env []string) result {
	var out, errb bytes.Buffer
	code := Run(context.Background(), Options{Home: w.home, Dir: w.proj, Environ: env, Stdout: &out, Stderr: &errb}, w.args(s))
	return result{code, out.String(), errb.String()}
}

func (w *world) runBash(s scenario, env []string) result {
	os.MkdirAll(filepath.Join(w.home, "bin"), 0o755)
	copyExec(w.t, *bashScript, filepath.Join(w.home, "bin", "flixlint"))
	c := exec.Command(*captureBash, append([]string{filepath.Join(w.home, "bin", "flixlint")}, w.args(s)...)...)
	c.Dir = w.proj
	c.Env = env
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	err := c.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		w.t.Fatal(err)
	}
	// bash の server は待たずに起きるので、記録が書き終わるのを少し待つ。
	time.Sleep(200 * time.Millisecond)
	return result{code, out.String(), errb.String()}
}

// report は 1 回の呼び出しで見える物の全部を、機械と時刻によらない字にする。
func (w *world) report(s scenario, r result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "== exit\n%d\n== stdout\n%s== stderr\n%s== java\n", r.code, r.stdout, r.stderr)
	if log, err := os.ReadFile(w.log); err == nil {
		b.Write(log)
	}
	b.WriteString("== server\n")
	if log, err := os.ReadFile(w.log + ".server"); err == nil {
		b.Write(log)
	}
	b.WriteString("== tree\n")
	for _, d := range []string{filepath.Join(w.proj, "b"), filepath.Join(w.home, "build")} {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			c, _ := os.ReadFile(p)
			h := sha256.Sum256(c)
			rel, _ := filepath.Rel(w.tmp, p)
			fmt.Fprintf(&b, "%s %s\n", filepath.ToSlash(rel), hex.EncodeToString(h[:])[:12])
			return nil
		})
	}
	return w.normalize(s, b.String())
}

var (
	reSock  = regexp.MustCompile(`[0-9a-f]{16}\.(sock|log)`)
	reKey   = regexp.MustCompile(`--engine-key [0-9a-f]{40}`)
	reToday = regexp.MustCompile(`FLIXLINT_TODAY=\d{4}-\d\d-\d\d`)
)

func (w *world) normalize(s scenario, out string) string {
	real, _ := filepath.EvalSymlinks(w.tmp)
	out = strings.ReplaceAll(out, real, "<T>")
	out = strings.ReplaceAll(out, w.tmp, "<T>")
	out = strings.ReplaceAll(out, cacheDir(runtime.GOOS, newEnv([]string{"HOME=h"})), "<CACHE>")
	out = reSock.ReplaceAllString(out, "<SOCK>.$1")
	out = reKey.ReplaceAllString(out, "--engine-key <KEY>")
	if s.noToday {
		out = reToday.ReplaceAllString(out, "FLIXLINT_TODAY=<TODAY>")
	}
	return out
}

// TestGolden は v0.9.2 の bash と同じ字（stdout・stderr・終了コード・java の argv と環境・書くファイル）になる事を見る。
func TestGolden(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("golden の java の記録は : 区切りの classpath と / のパス（Windows は classpath の単体テストで見る）")
	}
	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			w := newWorld(t, s)
			env := w.environ(s)
			if s.socket {
				defer w.openSocket(env)()
			}
			golden := filepath.Join("testdata", "golden", s.name+".txt")
			if *captureBash != "" {
				got := w.report(s, w.runBash(s, env))
				os.MkdirAll(filepath.Dir(golden), 0o755)
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got := w.report(s, w.runGo(s, env)); got != string(want) {
				t.Errorf("%s: bash（%s）と違う\n--- got\n%s", s.name, golden, got)
			}
		})
	}
}

var _ = io.Discard
