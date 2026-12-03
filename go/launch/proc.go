package launch

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// javaPath は起こす java（Options.Java か Environ の PATH の java。無ければ ""）。
func (r *run) javaPath() string {
	if r.o.Java != "" {
		return r.o.Java
	}
	return r.env.lookPath("java")
}

// childEnv は子の環境: Environ と、lint の道で決まった 7 つの FLIXLINT_*。
func (r *run) childEnv() []string { return r.env.with(r.settings) }

// java は java を dir で起こし、終了コードを返す。出力は Options の Stdout・Stderr へ。
func (r *run) java(dir string, args ...string) int {
	return r.javaTo(dir, r.o.Stdout, r.o.Stderr, false, args...)
}

// javaTo は出力の行き先を決めて java を起こす。quiet なら起こせない時も黙って 4 を返す。
// stdin は null（lint・索引・build-jar は stdin を読まない。開いたまま渡すと、読みに行く子が止まる）。
func (r *run) javaTo(dir string, stdout, stderr io.Writer, quiet bool, args ...string) int {
	java := r.javaPath()
	if java == "" {
		if !quiet {
			fmt.Fprintln(r.o.Stderr, "flixlint: cannot run java: not found on PATH")
		}
		return 4
	}
	c := exec.CommandContext(r.ctx, java, args...)
	c.Dir = dir
	c.Env = r.childEnv()
	c.Stdout, c.Stderr = stdout, stderr
	c.Cancel = func() error { return terminate(c) }
	c.WaitDelay = 5 * time.Second
	err := c.Run()
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return exitCode(ee)
	}
	if !quiet {
		fmt.Fprintf(r.o.Stderr, "flixlint: cannot run java: %v\n", err)
	}
	return 4
}
