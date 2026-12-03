package launch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// run は 1 回の呼び出しの状態。名前は bin/flixlint（v0.9.2）の変数にそろえる。
type run struct {
	ctx  context.Context
	o    Options
	env  env
	dir  string // Options.Dir の絶対パス
	home string // Options.Home の絶対パス

	flixJar, rules, projectRoot, stage, today, limits, limitsBase, factsOut, spans, buildDir, shim, javaOpts string
	offline                                                                                                  bool
	pkgs, jars, srcs                                                                                         []string
	resident, residentStop, check                                                                            bool
	versionFile, heapMB, idleMinutes, runLimit, timeout, timing, dumpRel, held                               string

	rulesMod                 string
	cache, root, identity    string
	socket, serverLog, jarID string
	settings, settingOpts    []string // lint の道で決まる 7 つの FLIXLINT_*（子の環境）と、常駐への --setting
}

func (r *run) die(msg string) int {
	fmt.Fprintf(r.o.Stderr, "flixlint: %s\n", msg)
	return 4
}

// abs は Go 自身がファイルに触る時のパス（相対なら Dir から）。java へ渡す字は渡された字のまま。
func (r *run) abs(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(r.dir, p)
}

var valueFlags = map[string]bool{
	"--flix-jar": true, "--rules": true, "--pkg": true, "--jar": true, "--stage": true, "--today": true, "--limits": true,
	"--limits-base": true, "--facts-out": true, "--spans": true, "--build-dir": true, "--shim": true, "--java-opts": true,
	"--project-root": true, "--version-file": true, "--heap-mb": true, "--idle-minutes": true, "--run-limit": true, "--timeout": true,
}

// parse は引数を左から読む。exit が 0 以上なら、その場で抜ける（--version・-h・--socket-name・誤り）。
func (r *run) parse(args []string) (exit int) {
	e := r.env
	r.flixJar = e.get("FLIX_JAR")
	r.stage = "typed"
	r.buildDir = "build/flixlint"
	r.shim = e.get("FLIXLINT_SHIM")
	r.javaOpts = e.get("FLIXLINT_JAVA_OPTS")
	if r.javaOpts == "" {
		r.javaOpts = "-Xss32m -XX:MaxRAMPercentage=35"
	}
	r.resident = e.get("FLIXLINT_RESIDENT") == "1"
	r.idleMinutes = e.get("FLIXLINT_RESIDENT_IDLE")
	if r.idleMinutes == "" {
		r.idleMinutes = "30"
	}
	r.runLimit = "900"
	r.timing = e.get("FLIXLINT_TIMING")
	r.dumpRel = e.get("FLIXLINT_DUMP_REL")
	r.held = e.get("FLIXLINT_HELD")

	for i := 0; i < len(args); i++ {
		a := args[i]
		if valueFlags[a] {
			if i+1 >= len(args) {
				return r.die(a + " needs a value")
			}
			v := args[i+1]
			i++
			switch a {
			case "--flix-jar":
				r.flixJar = v
			case "--rules":
				r.rules = v
			case "--pkg":
				r.pkgs = append(r.pkgs, "--pkg", v)
			case "--jar":
				r.jars = append(r.jars, "--jar", v)
			case "--stage":
				r.stage = v
			case "--today":
				r.today = v
			case "--limits":
				r.limits = v
			case "--limits-base":
				r.limitsBase = v
			case "--facts-out":
				r.factsOut = v
			case "--spans":
				r.spans = v
			case "--build-dir":
				r.buildDir = v
			case "--shim":
				r.shim = v
			case "--java-opts":
				r.javaOpts = v
			case "--project-root":
				r.projectRoot = v
			case "--version-file":
				r.versionFile = v
			case "--heap-mb":
				r.heapMB = v
			case "--idle-minutes":
				r.idleMinutes = v
			case "--run-limit":
				r.runLimit = v
			case "--timeout":
				r.timeout = v
			}
			continue
		}
		switch {
		case a == "--held":
			r.held = "1"
		case a == "--offline":
			r.offline = true
		case a == "--resident":
			r.resident = true
		case a == "--resident-stop":
			r.residentStop = true
		case a == "--check":
			r.check = true
		case a == "--socket-name":
			if len(args)-i < 3 {
				return r.die("--socket-name ROOT IDENTITY")
			}
			fmt.Fprintln(r.o.Stdout, socketName(args[i+1], args[i+2]))
			return 0
		case a == "--version":
			fmt.Fprintf(r.o.Stdout, "flixlint %s\n", r.homeVersion())
			return 0
		case a == "-h" || a == "--help":
			fmt.Fprint(r.o.Stdout, usage)
			return 0
		case strings.HasPrefix(a, "--"):
			fmt.Fprintf(r.o.Stderr, "flixlint: unknown option %s\n", a)
			fmt.Fprint(r.o.Stderr, usage)
			return 4
		default:
			r.srcs = append(r.srcs, a)
		}
	}
	return -1
}

var versionLine = regexp.MustCompile(`(?m)^version *= *"(.*)"$`)

// homeVersion は Home の flix.toml の version（当たる行が 2 つ以上なら改行でつなぐ。sed -n p と同じ）。
func (r *run) homeVersion() string {
	b, err := os.ReadFile(filepath.Join(r.home, "flix.toml"))
	if err != nil {
		return ""
	}
	var vs []string
	for _, m := range versionLine.FindAllStringSubmatch(strings.ReplaceAll(string(b), "\r\n", "\n"), -1) {
		vs = append(vs, m[1])
	}
	return strings.Join(vs, "\n")
}

var digits = regexp.MustCompile(`^[0-9]+$`)

// validate は §1.3 の検査（bin/flixlint の 144–159 行と同じ順）。0 以上なら抜ける。
func (r *run) validate() int {
	if v := r.homeVersion(); v != Version {
		return r.die(fmt.Sprintf("the sources in %s are version %q but this launcher is %s", r.home, v, Version))
	}
	if r.flixJar == "" && isExecutable(filepath.Join(r.home, "bin", "flix-jar")) {
		r.flixJar = findFlixJar(r.env, r.o.Stderr)
	}
	if r.flixJar == "" || !isRegular(r.abs(r.flixJar)) {
		return r.die("--flix-jar JAR (or FLIX_JAR) must point at flix.jar")
	}
	if !r.residentStop && !r.check && r.rules == "" && r.spans == "" {
		return r.die("--rules PATH/rules.flix is required (or --spans FILE for the index alone)")
	}
	if r.rules != "" && !isRegular(r.abs(r.rules)) {
		return r.die("rules file not found: " + r.rules)
	}
	if !r.residentStop && !r.check && len(r.srcs) == 0 {
		return r.die("at least one source directory is required")
	}
	if r.stage != "typed" && r.stage != "resolved" {
		return r.die("unknown --stage " + r.stage + " (typed or resolved)")
	}
	if r.today == "" {
		r.today = time.Now().Format("2006-01-02")
	}
	if r.limits != "" && !exists(r.abs(r.limits)) {
		return r.die("limits file or directory not found: " + r.limits)
	}
	if r.limitsBase != "" && r.limits == "" {
		return r.die("--limits-base needs --limits")
	}
	if r.limitsBase != "" && !exists(r.abs(r.limitsBase)) {
		return r.die("limits base file or directory not found: " + r.limitsBase)
	}
	for _, n := range []string{r.heapMB, r.idleMinutes, r.runLimit, r.timeout} {
		if n != "" && !digits.MatchString(n) {
			return r.die("--heap-mb, --idle-minutes, --run-limit and --timeout take a whole number (" + n + ")")
		}
	}
	if r.factsOut == "" {
		r.factsOut = r.buildDir + "/facts"
	}
	if !r.residentStop && !r.check {
		if err := os.MkdirAll(r.abs(r.buildDir), 0o755); err != nil {
			return r.die(fmt.Sprintf("cannot make %s: %v", r.buildDir, err))
		}
	}
	if r.rules != "" {
		m, err := rulesModule(r.abs(r.rules))
		if err != nil || m == "" {
			return r.die(r.rules + " must declare a module (mod MyRules { pub def rules(): Flixlint.RuleSet = ... })")
		}
		r.rulesMod = m
	}
	return -1
}

var modLine = regexp.MustCompile(`^[ \t\v\f\r]*(pub[ \t\v\f\r]+)?mod[ \t\v\f\r]+([A-Za-z0-9_.]+)`)

// rulesModule は rules.flix の最初の mod の名前（コメントの中の mod も拾う。grep -m1 と同じ）。
func rulesModule(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if m := modLine.FindStringSubmatch(line); m != nil {
			return m[2], nil
		}
	}
	return "", nil
}

func (r *run) main(args []string) int {
	if code := r.parse(args); code >= 0 {
		return code
	}
	if code := r.validate(); code >= 0 {
		return code
	}
	if code := r.prepareShim(); code >= 0 {
		return code
	}
	if code := r.identify(); code >= 0 {
		return code
	}
	if r.residentStop {
		if isSocket(r.abs(r.socket)) {
			r.residentClient("stop", nil, true)
		}
		return 0
	}
	engine := r.buildDir + "/engine"
	if !r.check {
		if err := os.RemoveAll(r.abs(engine + "/src")); err != nil {
			return r.die(fmt.Sprintf("cannot remove %s/src: %v", engine, err))
		}
		if err := os.MkdirAll(r.abs(engine+"/src/Flixlint"), 0o755); err != nil {
			return r.die(fmt.Sprintf("cannot make %s/src/Flixlint: %v", engine, err))
		}
	}
	factsArgs := []string{"--out", r.factsOut, "--names-out", engine + "/src/Flixlint/Names.flix"}
	if r.rules != "" {
		factsArgs = append(factsArgs, "--names-of", r.rules)
	}
	factsArgs = append(factsArgs, "--stage", r.stage)
	if r.spans != "" {
		factsArgs = append(factsArgs, "--spans", r.spans)
	}
	if r.projectRoot != "" {
		factsArgs = append(factsArgs, "--project-root", r.projectRoot)
	}
	if r.offline {
		factsArgs = append(factsArgs, "--offline")
	}
	factsArgs = append(factsArgs, r.pkgs...)
	factsArgs = append(factsArgs, r.jars...)
	factsArgs = append(factsArgs, r.srcs...)

	switch {
	case r.check:
		return r.runCheck()
	case r.rules == "":
		return r.runSpans(factsArgs)
	default:
		return r.runLint(engine, factsArgs)
	}
}

// factsFailed は facts が書けなかった訳を言い、code で抜ける。
// WhyNot: コンパイラの Resolution Error は依存が無いとは言わず、flix check が通るソースでもパッケージを渡さないとここで落ちるので、
// --pkg 無しの 3 にはその事を言う。
func (r *run) factsFailed(code int) int {
	if code == 3 && len(r.pkgs) == 0 {
		fmt.Fprint(r.o.Stderr, "flixlint: the sources do not compile. If they depend on packages that flixlint did not find, name the\n"+
			"          project with --project-root DIR, or pass them with --pkg lib/github/.../x.fpkg --jar\n"+
			"          lib/cache/.../y.jar (the compiler unpacks them into lib/ once 'flix check' has run).\n")
	}
	return code
}

func (r *run) runCheck() int {
	r.resident = true
	if r.versionFile != "" {
		os.Remove(r.abs(r.versionFile))
	}
	var rest []string
	if r.versionFile != "" {
		rest = []string{"--version-file", r.versionFile}
	}
	status := r.viaResident("check", rest)
	if status == noServer {
		status = r.java(r.dir, append(strings.Fields(r.javaOpts), "-jar", r.flixJar, "check")...)
	}
	return status
}

// runSpans は --rules 無しの索引だけ。常駐の server も受ける（名前を引く道具は編集のたびに流し直すので、温まったコンパイラが効く）。
func (r *run) runSpans(factsArgs []string) int {
	status := r.viaResident("spans", factsArgs)
	if status == noServer {
		status = r.java(r.dir, append(append(strings.Fields(r.javaOpts), "-cp", r.classpath(), "flixlint.Facts"), factsArgs...)...)
	}
	if status != 0 {
		return r.factsFailed(status)
	}
	return 0
}
