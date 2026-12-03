package refactor

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ホストの launcher（数十 MB の実行ファイル）を組み直しても、索引の鍵は変わらない。
func TestLauncherKeyIgnoresExecutableContent(t *testing.T) {
	root := project(t)
	home := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(home, "shim"), 0o755))
	must(t, os.WriteFile(filepath.Join(home, "shim", "Facts.scala"), []byte("object Facts\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(home, "flix.toml"), []byte("version = \"0.10.0\"\n"), 0o644))
	exe := filepath.Join(t.TempDir(), "fge-go")
	b := Builder{Root: root, Config: defaults(), Launcher: Launcher{Cmd: []string{exe, "flixlint", "--home", home}, Home: home}}
	must(t, os.WriteFile(exe, []byte("build 1"), 0o755))
	before := b.envKey()
	must(t, os.WriteFile(exe, []byte("build 2, longer"), 0o755))
	if after := b.envKey(); after != before {
		t.Fatal("実行ファイルの中身で鍵が変わった")
	}
	must(t, os.WriteFile(filepath.Join(home, "shim", "Facts.scala"), []byte("object Facts2\n"), 0o644))
	if after := b.envKey(); after == before {
		t.Fatal("Home の shim が変わっても鍵が同じ")
	}
}

// Options.Launcher があれば flixlint を探さず（submodule も PATH の flixlint も無いゲームで止まらない）、頭の argv にそれを使う。
func TestRunUsesGivenLauncher(t *testing.T) {
	root := project(t)
	must(t, os.Remove(filepath.Join(root, "flixlint")))
	t.Setenv("FGE_FLIXLINT", "")
	t.Setenv("FLIXLINT_BIN", "")
	t.Setenv("PATH", t.TempDir())
	var heads [][]string
	calls := 0
	inner := fakeRunner(&calls)
	run := func(s Stage, desc, dir string, cmd []string, log string) int {
		heads = append(heads, cmd[:2])
		return inner(s, desc, dir, cmd, log)
	}
	l := &Launcher{Cmd: []string{"/host/fge-go", "flixlint"}, Home: t.TempDir()}
	var out, errOut strings.Builder
	code := Run(&out, &errOut, root, []string{"search", "Shape"}, Options{Run: run, Log: io.Discard, Launcher: l,
		Version: func(string) string { return "flixlint " + MinFlixlintInst }})
	if strings.Contains(errOut.String(), "見つかりません") {
		t.Fatalf("flixlint を探しに行った: %s", errOut.String())
	}
	if len(heads) == 0 || heads[0][0] != "/host/fge-go" || heads[0][1] != "flixlint" {
		t.Fatalf("頭が Launcher.Cmd でない: %v（code %d・%s）", heads, code, errOut.String())
	}
}

// unused-use の lint も Launcher の頭で流し、汎用の AST の名前は Launcher.Home の shim/AstNames.scala から読む。
func TestUnusedUseAndAstNamesUseLauncher(t *testing.T) {
	root := project(t)
	var head []string
	b := Builder{Root: root, Config: defaults(), Launcher: Launcher{Cmd: []string{"/host/fge-go", "flixlint"}, Home: t.TempDir()},
		Log: io.Discard, Version: func(string) string { return "flixlint " + MinFlixlintInst },
		Run: func(_ Stage, _, _ string, cmd []string, _ string) int { head = cmd; return 4 }}
	b.UnusedUses()
	if len(head) < 2 || head[0] != "/host/fge-go" || head[1] != "flixlint" {
		t.Fatalf("unused-use の頭: %v", head)
	}
	if _, err := loadAstNames(b.Launcher.Home); err == nil || !strings.Contains(err.Error(), filepath.Join(b.Launcher.Home, "shim", "AstNames.scala")) {
		t.Fatalf("AstNames を Home から読んでいない: %v", err)
	}
}
