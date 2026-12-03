package launch

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// runLint は facts を書き、規則の engine（Flixlint の library ＋ shim が書く Names.flix ＋ rules.flix ＋ main）で判定する。
// engine.jar がこの鍵で組んである時は facts と同じ JVM で（flixlint.Lint）、組み直した直後だけ engine.jar の JVM で流す。
// WhyNot: 毎回 flix run でばらの .flix を流さない — 組むのに数秒かかるので、jar を元のソースの hash で鍵にし、規則か、規則が書く名前が
// 変わった時だけ組み直す。
func (r *run) runLint(engine string, factsArgs []string) int {
	src := r.abs(engine + "/src")
	libs, err := flixFiles(filepath.Join(r.home, "src", "Flixlint"))
	if err != nil || len(libs) == 0 {
		return r.die(fmt.Sprintf("cannot read the rule engine's sources in %s/src/Flixlint: %v", r.home, err))
	}
	for _, f := range libs {
		if err := copyFile(filepath.Join(r.home, "src", "Flixlint", f), filepath.Join(src, "Flixlint", f)); err != nil {
			return r.die(err.Error())
		}
	}
	if err := copyFile(filepath.Join(r.home, "src", "Flixlint.flix"), filepath.Join(src, "Flixlint.flix")); err != nil {
		return r.die(err.Error())
	}
	if err := copyFile(r.abs(r.rules), filepath.Join(src, "Rules.flix")); err != nil {
		return r.die(err.Error())
	}
	main := fmt.Sprintf("def main(): Unit \\ IO = Flixlint.Engine.lint(%s.rules())\n", r.rulesMod)
	if err := os.WriteFile(filepath.Join(src, "Main.flix"), []byte(main), 0o644); err != nil {
		return r.die(err.Error())
	}
	key, err := r.engineKey(src)
	if err != nil {
		return r.die(err.Error())
	}

	// engine の設定（Flixlint.Engine.settingsOf）。1 回きりの JVM（flixlint.Lint・engine.jar）には環境で、常駐へは --setting で渡す。
	// WhyNot: 常駐の client に自分の環境から読ませない — server の engine は呼び手の環境を見ないので、client が名前を知らない設定は
	// そこでだけ消えた（0.7.1 の FLIXLINT_TIMING）。
	r.settings = []string{"FLIXLINT_FACTS=" + r.factsOut, "FLIXLINT_TODAY=" + r.today, "FLIXLINT_LIMITS=" + r.limits,
		"FLIXLINT_LIMITS_BASE=" + r.limitsBase, "FLIXLINT_TIMING=" + r.timing, "FLIXLINT_DUMP_REL=" + r.dumpRel, "FLIXLINT_HELD=" + r.held}
	for _, s := range r.settings {
		r.settingOpts = append(r.settingOpts, "--setting", s)
	}

	os.Remove(r.abs(engine + "/wanted-hash"))
	lintArgs := append([]string{"--engine", engine, "--engine-key", key}, factsArgs...)
	status := r.viaResident("lint", lintArgs)
	if status == noServer {
		status = r.java(r.dir, append(append(strings.Fields(r.javaOpts), "-cp", r.classpath(), "flixlint.Lint"), lintArgs...)...)
	}
	switch status {
	case needsBuild:
	case 3, 4:
		return r.factsFailed(status)
	default:
		return status
	}

	edir := r.abs(engine)
	if err := os.WriteFile(filepath.Join(edir, "flix.toml"), []byte("[package]\nversion = \"0.0.0\"\nflix = \"0.0.0\"\n"), 0o644); err != nil {
		return r.die(err.Error())
	}
	os.Remove(filepath.Join(edir, "built-hash"))
	logPath := filepath.Join(edir, "build.log")
	log, err := os.Create(logPath)
	if err != nil {
		return r.die(err.Error())
	}
	// WhyNot: --flix-jar を渡された字のまま渡さない — build-jar は engine のディレクトリで走るので、相対の字では見つからない。
	code := r.javaTo(edir, log, log, true, append(strings.Fields(r.javaOpts), "-jar", r.abs(r.flixJar), "build-jar", "--no-install")...)
	log.Close()
	if code != 0 {
		fmt.Fprintf(r.o.Stderr, "flixlint: the rules do not compile (%s; the names come from %s/src/Flixlint/Names.flix):\n", r.rules, engine)
		b, _ := os.ReadFile(logPath)
		for _, line := range compileErrors(string(b), r.rules) {
			fmt.Fprintln(r.o.Stderr, line)
		}
		fmt.Fprintf(r.o.Stderr, "flixlint: the whole compiler output is in %s/build.log\n", engine)
		return 2
	}
	if err := copyFile(filepath.Join(edir, "wanted-hash"), filepath.Join(edir, "built-hash")); err != nil {
		return r.die(err.Error())
	}
	return r.java(r.dir, append(strings.Fields(r.javaOpts), "-jar", engine+"/artifact/engine.jar")...)
}

// engineKey は engine.jar の鍵: compiler（jarID）と、Names.flix を除く engine の全ソース（Names.flix は shim が書いた後で足す）。
// WhyNot: compiler の jar を鍵から外さない — engine.jar を組むのはそれなので、同じ規則で別の FLIX_JAR だと前の compiler の jar を使ってしまう。
// 並びはバイト順（bash の LC_ALL=C の glob と同じ）。
func (r *run) engineKey(src string) (string, error) {
	h := sha1.New()
	h.Write([]byte(r.jarID + "\n"))
	for _, d := range []string{src, filepath.Join(src, "Flixlint")} {
		files, err := flixFiles(d)
		if err != nil {
			return "", err
		}
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(d, f))
			if err != nil {
				return "", err
			}
			h.Write(b)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// flixFiles は dir の *.flix の名前をバイト順で（先頭が . の名前は外す。shell の glob と同じ）。
func flixFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if strings.HasSuffix(n, ".flix") && !strings.HasPrefix(n, ".") {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}

var noiseLine = regexp.MustCompile(`^[ \t\v\f\r]*$|^[ \t\v\f\r]*\[|^(Found|Resolving|Downloading|  Running|Dependency resolution)`)

// compileErrors は build-jar の出力から読むに値する頭の 60 行。engine は規則のファイルを src/Rules.flix として組むので、そのパスを
// --rules の字へ戻す。
// WhyNot: 最後の 60 行にしない — Flix は誤りを順に出し、後の物はたいてい最初の物から出るので、終わりは派生の雑音で頭が読むべき 1 つ。
func compileErrors(log, rules string) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(log, "\r", "\n"), "\n") {
		if noiseLine.MatchString(line) {
			continue
		}
		out = append(out, strings.ReplaceAll(line, "src/Rules.flix", rules))
		if len(out) == 60 {
			break
		}
	}
	return out
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return fmt.Errorf("cannot copy %s: %v", from, err)
	}
	if err := os.WriteFile(to, b, 0o644); err != nil {
		return fmt.Errorf("cannot copy to %s: %v", to, err)
	}
	return nil
}
