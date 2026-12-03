package launch

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// prepareShim は shim の jar を決める（--shim・FLIXLINT_SHIM か、Home の build/flixlint-shim.jar を要る時だけ組む）。
// WhyNot: 組んだ shim を build ディレクトリの下に置かない — shim/*.scala と compiler の jar だけで決まり、lint するプロジェクトに
// よらないので、ソースの隣の 1 つで機械の全部のプロジェクトに足りる。
func (r *run) prepareShim() int {
	if r.shim != "" {
		if !isRegular(r.abs(r.shim)) {
			return r.die("shim jar not found: " + r.shim)
		}
		return -1
	}
	r.shim = filepath.Join(r.home, "build", "flixlint-shim.jar")
	if !r.shimStale() {
		return -1
	}
	// WhyNot: devbox を必ず挟まない — release の tarball で置いた所に devbox.json があるとは限らず、PATH に scala-cli があれば要らない。
	var tool []string
	if exists(filepath.Join(r.home, "devbox.json")) && r.env.lookPath("devbox") != "" {
		tool = []string{r.env.lookPath("devbox"), "run", "--", "scala-cli"}
	} else if p := r.env.lookPath("scala-cli"); p != "" {
		tool = []string{p}
	} else {
		fmt.Fprint(r.o.Stderr, "flixlint: the shim is not built and scala-cli was not found.\n"+
			"          install scala-cli (flixlint's devbox.json has it), or pass a prebuilt jar with\n"+
			"          --shim JAR / FLIXLINT_SHIM=JAR (the release has flixlint-shim-<flix version>.jar).\n")
		return 4
	}
	os.MkdirAll(filepath.Join(r.home, "build"), 0o755)
	fmt.Fprintln(r.o.Stderr, "flixlint: building the shim")
	// WhyNot: --jar に渡された字のまま渡さない — scala-cli は Home で走るので、相対の --flix-jar では組めない。
	args := append(tool[1:], "--power", "package", "shim", "--jar", r.abs(r.flixJar), "--library", "-o", r.shim, "-f")
	c := exec.CommandContext(r.ctx, tool[0], args...)
	c.Dir = r.home
	c.Env = r.childEnv()
	c.Stdout, c.Stderr = io.Discard, r.o.Stderr
	if err := c.Run(); err != nil {
		return r.die("the shim did not build (scala-cli package shim)")
	}
	return -1
}

// shimStale は jar が無いか、shim/ の下の *.scala に jar より新しい物があるか（shim/ が無ければ組まない）。
func (r *run) shimStale() bool {
	jar, err := os.Stat(r.shim)
	if err != nil {
		return true
	}
	stale := false
	filepath.WalkDir(filepath.Join(r.home, "shim"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || stale || !strings.HasSuffix(d.Name(), ".scala") {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(jar.ModTime()) {
			stale = true
		}
		return nil
	})
	return stale
}
