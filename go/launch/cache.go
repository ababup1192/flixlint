package launch

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// cacheDir はユーザーの cache（macOS ~/Library/Caches・Windows %LOCALAPPDATA%・他 $XDG_CACHE_HOME か ~/.cache）の下の flixlint。
// WhyNot: os.UserCacheDir にしない — 既定の当て方（空の値の扱い・Windows の無い時の置き場）を README の式と字までそろえるため。
func cacheDir(goos string, e env) string {
	switch goos {
	case "darwin":
		return e.get("HOME") + "/Library/Caches/flixlint"
	case "windows":
		base := e.get("LOCALAPPDATA")
		if base == "" {
			base = e.get("HOME") + "/AppData/Local"
		}
		return base + "/flixlint"
	default:
		base := e.get("XDG_CACHE_HOME")
		if base == "" {
			base = e.get("HOME") + "/.cache"
		}
		return base + "/flixlint"
	}
}

// socketName は常駐の socket の名前: root・改行・identity の SHA-256 の先頭 16 字（README "Resident server"・全部の client で同じ式）。
func socketName(root, identity string) string {
	h := sha256.Sum256([]byte(root + "\n" + identity))
	return hex.EncodeToString(h[:])[:16]
}

// classpath は compiler と shim を 1 つの java -cp に。Windows の java は ; でつないだ C:\... だけを読む。
// WhyNot: filepath.ListSeparator を後から 1 つの字に足して割らない — C:\... の : で切れる。
func classpath(goos, flixJar, shim string) string {
	if goos == "windows" {
		return flixJar + ";" + shim
	}
	return flixJar + ":" + shim
}

func (r *run) classpath() string { return classpath(runtime.GOOS, r.flixJar, r.shim) }

// fileID は「パス 大きさ 時刻（秒）」。engine.jar の鍵と hash の cache の鍵になる（compiler の jar を毎回 hash しないため）。
// WhyNot: 大きさを BSD の wc の字（頭に空白・7 桁の幅）に合わせない — bash と並べて使う期間は無く、ずれても切り替えの直後に 1 回作り直すだけ。
func (r *run) fileID(p string) string {
	info, err := os.Stat(r.abs(p))
	if err != nil {
		return p + " 0 unknown"
	}
	return p + " " + strconv.FormatInt(info.Size(), 10) + " " + strconv.FormatInt(info.ModTime().Unix(), 10)
}

// contentHash はファイルの中身の SHA-256。パス・大きさ・時刻ごとに cache へ置く（compiler の jar は数十 MB ある）。
func (r *run) contentHash(p string) (string, error) {
	k := sha256.Sum256([]byte(r.fileID(p)))
	kept := r.cache + "/hash/" + hex.EncodeToString(k[:])[:32]
	if b, err := os.ReadFile(r.abs(kept)); err == nil {
		line, _, _ := strings.Cut(string(b), "\n")
		return line, nil
	}
	f, err := os.Open(r.abs(p))
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err := os.MkdirAll(r.abs(r.cache+"/hash"), 0o755); err == nil {
		tmp := r.abs(kept) + "." + strconv.Itoa(os.Getpid())
		if os.WriteFile(tmp, []byte(sum+"\n"), 0o644) == nil {
			os.Rename(tmp, r.abs(kept))
		}
	}
	return sum, nil
}

// identify は root・identity・socket を決める。
// 常駐の server はプロジェクトの根（今の所）と identity（compiler と shim の bytes）ごとに 1 つ。
// WhyNot: socket を build ディレクトリやプロジェクトの下に置かない — Unix socket のパスは 100 バイトほどで切れ、ユーザーの cache は短い。
func (r *run) identify() int {
	r.jarID = r.fileID(r.flixJar)
	r.cache = cacheDir(runtime.GOOS, r.env)
	root, err := filepath.EvalSymlinks(r.dir)
	if err != nil {
		root = r.dir
	}
	r.root = root
	fh, err := r.contentHash(r.flixJar)
	if err != nil {
		return r.die(fmt.Sprintf("cannot read %s: %v", r.flixJar, err))
	}
	sh, err := r.contentHash(r.shim)
	if err != nil {
		return r.die(fmt.Sprintf("cannot read %s: %v", r.shim, err))
	}
	r.identity = "flix=" + fh + " shim=" + sh
	r.socket = r.cache + "/" + socketName(r.root, r.identity) + ".sock"
	r.serverLog = strings.TrimSuffix(r.socket, ".sock") + ".log"
	// WhyNot: パスが切れる所（長い $HOME）で常駐を立てない — 1 回きりの JVM は遅いだけで、誤りではない。
	if len(r.socket) > 100 {
		r.resident = false
		r.socket = "/nonexistent"
	}
	return -1
}

func isSocket(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode()&os.ModeSocket != 0
}
