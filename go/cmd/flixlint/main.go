// flixlint は Flix の設計の規則を compiler の AST で見る（go/launch の CLI。bin/flixlint の sh がこれを組んで流す）。
// flixlint --help。
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/ababup1192/flixlint/go/launch"
)

func main() {
	home, ok := findHome()
	if !ok {
		fmt.Fprintln(os.Stderr, "flixlint: cannot find flixlint's sources (set FLIXLINT_HOME to the directory that has flix.toml)")
		os.Exit(4)
	}
	ctx, cancel := context.WithCancel(context.Background())
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	var got os.Signal
	done := make(chan struct{})
	go func() {
		select {
		case got = <-sigs:
			cancel()
		case <-done:
		}
	}()
	code := launch.Run(ctx, launch.Options{Home: home, Stdout: os.Stdout, Stderr: os.Stderr}, os.Args[1:])
	close(done)
	if got != nil {
		// 呼び手（make・heavy）からは、bash の時と同じく signal で落ちたように見せる。
		reraise(got)
	}
	os.Exit(code)
}

// findHome は FLIXLINT_HOME（bin/flixlint が渡す）か、実行ファイル（build/go/flixlint）の 2 つ上で flix.toml のある所。
func findHome() (string, bool) {
	if h := os.Getenv("FLIXLINT_HOME"); h != "" {
		return h, true
	}
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	h := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if _, err := os.Stat(filepath.Join(h, "flix.toml")); err != nil {
		return "", false
	}
	return h, true
}
