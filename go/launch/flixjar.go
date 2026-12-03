package launch

import (
	"fmt"
	"io"
	"path/filepath"
)

// findFlixJar は bin/flix-jar と同じ順で compiler の jar を探す: FLIX_JAR → PATH の flix の実体の隣の share/java/flix/flix.jar →
// flix_game_engine の devbox の profile（FLIXLINT_ENGINE_ROOT）の同じ所 → その bin/flix.jar。無ければ 2 行を w へ出して ""。
// WhyNot: flix コマンドを直に起こさない — 自分専用の JRE を同梱していて手元の jdk と別の版になるので、jar だけを借りる。
func findFlixJar(e env, w io.Writer) string {
	if p := e.get("FLIX_JAR"); p != "" && isRegular(p) {
		return p
	}
	if exe := e.lookPath("flix"); exe != "" {
		if j := jarBeside(exe); j != "" {
			return j
		}
	}
	root := e.get("FLIXLINT_ENGINE_ROOT")
	if root == "" {
		root = e.get("HOME") + "/Desktop/flix_game_engine"
	}
	if j := jarBeside(root + "/.devbox/nix/profile/default/bin/flix"); j != "" {
		return j
	}
	if j := root + "/bin/flix.jar"; isRegular(j) {
		return j
	}
	fmt.Fprint(w, "flix.jar not found. Pass it with FLIX_JAR=/path/to/flix.jar (or --flix-jar JAR).\n"+
		"Download flix.jar from https://github.com/flix/flix/releases (the version in flix.toml).\n")
	return ""
}

// jarBeside は nix と devbox の profile の形（bin/flix と share/java/flix/flix.jar が同じ prefix の下）で jar を引く。
func jarBeside(exe string) string {
	real, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return ""
	}
	j := filepath.Join(filepath.Dir(filepath.Dir(real)), "share", "java", "flix", "flix.jar")
	if !isRegular(j) {
		return ""
	}
	return j
}
