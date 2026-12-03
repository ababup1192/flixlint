package launch

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// env は Options.Environ を読む口。同じ名前が 2 度あれば後ろが勝つ（exec と同じ）。
type env struct {
	list []string
}

func newEnv(list []string) env { return env{list: list} }

func (e env) get(k string) string {
	v := ""
	for _, kv := range e.list {
		if name, val, ok := strings.Cut(kv, "="); ok && sameName(name, k) {
			v = val
		}
	}
	return v
}

// with は kvs（NAME=値）で上書きした写し。
func (e env) with(kvs []string) []string {
	out := make([]string, 0, len(e.list)+len(kvs))
	for _, kv := range e.list {
		name, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, n := range kvs {
			if nn, _, _ := strings.Cut(n, "="); sameName(nn, name) {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return append(out, kvs...)
}

func sameName(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// lookPath は Environ の PATH から name の実行ファイルを引く（無ければ ""）。
// WhyNot: exec.LookPath にしない — あれはプロセスの PATH を読み、Options.Environ と食い違う。
func (e env) lookPath(name string) string {
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".bat", ".cmd", ""}
		if pe := e.get("PATHEXT"); pe != "" {
			exts = append(strings.Split(strings.ToLower(pe), ";"), "")
		}
	}
	for _, d := range filepath.SplitList(e.get("PATH")) {
		if d == "" {
			d = "."
		}
		for _, x := range exts {
			p := filepath.Join(d, name+x)
			if isExecutable(p) {
				return p
			}
		}
	}
	return ""
}

func isExecutable(p string) bool {
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

func isRegular(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
