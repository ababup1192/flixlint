package launch

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// 常駐の client（shim/Resident.scala）が返す、外へ出さない番号。
const (
	needsBuild = 10 // engine.jar を組み直す
	noServer   = 11 // 答える server が無い（素の道へ）
	lost       = 12 // server が走っている間に消えた
	timedOut   = 13 // --timeout を超えた
)

// residentClient は常駐へ 1 回頼む。client は bytes を写すだけの JVM なので、最適化の compiler と並列の GC を外す。
// discard なら出力も失敗も捨てる（--resident-stop）。
func (r *run) residentClient(kind string, rest []string, discard bool) int {
	args := []string{"-XX:TieredStopAtLevel=1", "-XX:+UseSerialGC", "-cp", r.classpath(), "flixlint.Resident", "client",
		"--socket", r.socket, "--root", r.root, "--identity", r.identity, "--kind", kind}
	if r.timeout != "" {
		args = append(args, "--timeout", r.timeout)
	}
	args = append(args, r.settingOpts...)
	args = append(args, rest...)
	if discard {
		return r.javaTo(r.dir, io.Discard, io.Discard, true, args...)
	}
	return r.java(r.dir, args...)
}

// startServer は常駐の server を切り離して起こす（待たない。flixlint が抜けても残る）。
func (r *run) startServer() {
	opts := strings.Fields(r.javaOpts)
	// -Xmx は既定の -XX:MaxRAMPercentage より勝つ。
	if r.heapMB != "" {
		opts = append(opts, "-Xmx"+r.heapMB+"m")
	}
	os.MkdirAll(r.abs(r.cache), 0o755)
	fmt.Fprintf(r.o.Stderr, "flixlint: starting the resident server (log: %s)\n", r.serverLog)
	args := append(opts, "-cp", r.classpath(), "flixlint.Resident", "server", "--socket", r.socket, "--root", r.root,
		"--identity", r.identity, "--idle-minutes", r.idleMinutes, "--run-limit", r.runLimit)
	log, err := os.OpenFile(r.abs(r.serverLog), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer log.Close()
	java := r.javaPath()
	if java == "" {
		fmt.Fprintln(log, "flixlint: java was not found on PATH")
		return
	}
	// WhyNot: exec.CommandContext にしない — 呼び手の ctx が切れても server は次の呼び出しのために残す。
	c := exec.Command(java, args...)
	c.Dir = r.dir
	c.Env = r.childEnv()
	c.Stdout, c.Stderr = log, log
	detach(c)
	if err := c.Start(); err != nil {
		fmt.Fprintf(log, "flixlint: cannot start java: %v\n", err)
		return
	}
	c.Process.Release()
}

// viaResident は常駐の server が居ればそれで流し（--resident なら起こし）、誰も受けなければ noServer。
// 居る server には必ず並ぶ（忙しい server はそう言い、順番を待つ）。走っている間に消えた server（lost）は 1 度だけ起こし直して
// 頼み直す。それも消えたら、lint は 1 回きりの JVM で流し、索引は止まる（typed の compiler の JVM 2 本は並ばない）。
func (r *run) viaResident(kind string, rest []string) int {
	status := noServer
	if isSocket(r.abs(r.socket)) {
		status = r.residentClient(kind, rest, false)
	}
	if status == lost {
		fmt.Fprintln(r.o.Stderr, "flixlint: the resident server stopped during the run; starting it again")
	}
	if (status == noServer && r.resident) || status == lost {
		r.startServer()
		status = r.residentClient(kind, append([]string{"--wait", "60"}, rest...), false)
		if status == lost {
			fmt.Fprintf(r.o.Stderr, "flixlint: the resident server stopped during the run again (log: %s)\n", r.serverLog)
			if kind == "lint" {
				status = noServer
			} else {
				status = 4
			}
		}
	}
	if status == timedOut {
		status = 4
	}
	return status
}
