// Package launch は flixlint の起動の口（bin/flixlint がしていた事の全部）: 引数を読み、shim の jar をそろえ、常駐の server か
// 1 回きりの JVM で facts・索引・規則の engine を流す。引数・出力・終了コードは v0.9.2 の bin/flixlint（bash）と同じ。
package launch

import (
	"context"
	"io"
	"os"
	"path/filepath"
)

// Version はこの launcher の版。flix.toml の version と同じ（go test がそろいを見る）。engine は go.mod でこれを引き、
// clone する flixlint の tag もこれから決める。
const Version = "0.10.0"

// Options は 1 回の flixlint の呼び出しの外回り。プロセス全体の状態（cwd・環境変数・os.Stdout）は読まない。
type Options struct {
	// Home は flixlint のソースの置き場（flix.toml・src/Flixlint*.flix・shim/・devbox.json・bin/flix-jar）。
	Home string
	// Dir は走らせる所（bash の pwd）。相対パスはここから解く。空なら今の所。
	Dir string
	// Environ は環境（nil なら os.Environ()）。読むのも、子へ渡すのも、PATH から道具を引くのもここから。
	Environ []string
	// Java は java の実行ファイル（空なら Environ の PATH の java）。
	Java string
	// Stdout・Stderr は nil なら捨てる。*os.File ならそのまま子へ渡る。
	Stdout, Stderr io.Writer
}

// Run は flixlint を 1 回流し、終了コードを返す（0 違反無し・1 違反・2 規則が違う・3 ソースが組めない・4 呼び方か環境の誤り）。
// ctx が切れたら、起こした java を止める（常駐の server は止めない）。
func Run(ctx context.Context, o Options, args []string) int {
	r, err := newRun(ctx, o)
	if err != nil {
		return r.die(err.Error())
	}
	return r.main(args)
}

func newRun(ctx context.Context, o Options) (*run, error) {
	r := &run{ctx: ctx, o: o}
	if r.o.Stdout == nil {
		r.o.Stdout = io.Discard
	}
	if r.o.Stderr == nil {
		r.o.Stderr = io.Discard
	}
	if r.o.Environ == nil {
		r.o.Environ = os.Environ()
	}
	r.env = newEnv(r.o.Environ)
	dir := r.o.Dir
	if dir == "" {
		dir = "."
	}
	d, err := filepath.Abs(dir)
	if err != nil {
		return r, err
	}
	r.dir = d
	if r.o.Home != "" {
		if h, err := filepath.Abs(r.o.Home); err == nil {
			r.home = h
		}
	}
	return r, nil
}
