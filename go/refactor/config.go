package refactor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Name は規約ファイルの名前（bin/lint-rules/<Name>.json と <Name>.local.json）。
const Name = "refactor"

// Config は道具の設定。engine が配る refactor.json の上に、ゲームの refactor.local.json で書いた欄だけを重ねる。
type Config struct {
	Note string `json:"note,omitempty"`
	// Flixlint は bin/flixlint の場所（根からの相対か絶対）。空なら flixlint/bin/flixlint（submodule）→ PATH。
	Flixlint string `json:"flixlint,omitempty"`
	// FlixJar は flix.jar の場所。空なら FLIX_JAR → engine の bin/flix.jar → flixlint の bin/flix-jar に任せる。
	FlixJar string `json:"flixJar,omitempty"`
	// Sources は索引に入れるフォルダ（在る物だけ使う）。
	Sources []string `json:"sources,omitempty"`
	// Verify は書き換えの後に流す確かめの口（--apply の後。expand-wildcard など）。
	Verify string `json:"verify,omitempty"`
	// VerifyTests は def を消した後の確かめ（remove-dead。テストも消すのでテストまで流す）。
	VerifyTests string `json:"verifyTests,omitempty"`
	// TestDirs はテストのフォルダ（remove-dead が「テストからだけ参照される」を決める）。
	TestDirs []string `json:"testDirs,omitempty"`
	// Library は fpkg で配るライブラリか（true・false・"auto"）。auto（既定）は flix.toml の [package] に repository が
	// ある時（パッケージとして出す物）にライブラリと見る。ライブラリでは remove-dead が pub の def を消さない。
	Library LibraryMode `json:"library,omitempty"`
	// JavaOpts は flixlint の JVM に渡す物（空なら flixlint の既定）。
	JavaOpts string `json:"javaOpts,omitempty"`
	// Rewrites は rewrite --rule <名前> の型紙の組（名前は lint の規則の名前にすると、規則の hint から --rule でそのまま呼べる）。
	// engine の物にゲームの refactor.local.json の物を名前ごとに重ねる（同じ名前はゲームの物）。
	Rewrites map[string][]RewriteRule `json:"rewrites,omitempty"`
	// EntryTables は入口の表の def の名前（短い名前。既定 jobs＝常駐の窓なしのゲームの jobs()）。この def の中から使う def と、
	// 入口のファイルに Mod.x が出る時の Mod.xJob は、名前で呼ばれる入口として remove-dead・make-private が外さない。
	EntryTables []string `json:"entryTables,omitempty"`
	// WhyNot: 依存（lib/）を用意する口は持たない。依存を入れるのは flix の 1 つの源（flix check・段 C から flixlint の
	// Bootstrap）で、無い時は索引が止めて next に make check を出す（refactor-tool-design §8.1）。
}

// defaults は設定ファイルが 1 つも無い時の値（配る refactor.json と同じ）。
func defaults() Config {
	return Config{Sources: []string{"src", "test"}, Verify: "make check", VerifyTests: "make test", TestDirs: []string{"test"}, EntryTables: []string{"jobs"}}
}

// LoadConfig は root の bin/lint-rules/refactor.json と refactor.local.json を重ねて読む。
// どちらも無ければ既定値（まだ追随していないゲームでも読むだけの操作は動く）。
func LoadConfig(root string) (Config, error) {
	c := defaults()
	for _, name := range []string{Name + ".json", Name + ".local.json"} {
		path := filepath.Join(root, "bin", "lint-rules", name)
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return c, err
		}
		var over Config
		if err := json.Unmarshal(data, &over); err != nil {
			return c, fmt.Errorf("JSON として壊れています (%s): %v", path, err)
		}
		c = c.with(over)
	}
	return c, nil
}

// with は over の空でない欄だけを重ねた設定を返す。
func (c Config) with(over Config) Config {
	if over.Flixlint != "" {
		c.Flixlint = over.Flixlint
	}
	if over.FlixJar != "" {
		c.FlixJar = over.FlixJar
	}
	if len(over.Sources) > 0 {
		c.Sources = over.Sources
	}
	if over.Verify != "" {
		c.Verify = over.Verify
	}
	if over.VerifyTests != "" {
		c.VerifyTests = over.VerifyTests
	}
	if len(over.TestDirs) > 0 {
		c.TestDirs = over.TestDirs
	}
	if over.Library != "" {
		c.Library = over.Library
	}
	if over.JavaOpts != "" {
		c.JavaOpts = over.JavaOpts
	}
	if len(over.EntryTables) > 0 {
		c.EntryTables = over.EntryTables
	}
	if len(over.Rewrites) > 0 {
		merged := map[string][]RewriteRule{}
		for k, v := range c.Rewrites {
			merged[k] = v
		}
		for k, v := range over.Rewrites {
			merged[k] = v
		}
		c.Rewrites = merged
	}
	return c
}

// abs は根からの相対を絶対にする。
func abs(root, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}

// Launcher は索引と lint を流す flixlint の起こし方。
type Launcher struct {
	// Cmd は頭の argv（bin/flixlint なら [パス]、ホストが自分の中の launcher を使うなら [自分, "flixlint", "--home", Home, …]）。
	Cmd []string
	// Home はその flixlint のソースの置き場（shim/*.scala・shim/AstNames.scala・flix.toml・bin/flix-jar）。
	Home string
}

// LauncherAt は bin/flixlint のパスから Launcher を作る（Home は symlink を辿った物の親の親）。
func LauncherAt(path string) Launcher {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		real = path
	}
	return Launcher{Cmd: []string{path}, Home: filepath.Dir(filepath.Dir(real))}
}

// String は人に見せる字（頭の argv を空白でつなぐ）。
func (l Launcher) String() string { return strings.Join(l.Cmd, " ") }

// FindFlixlint は bin/flixlint を探す: --flixlint → FGE_FLIXLINT → FLIXLINT_BIN（bin/flix-search などが渡す）→ 設定の flixlint → 根の flixlint/bin/flixlint → PATH。
func FindFlixlint(root, flag string, c Config) (Launcher, error) {
	p, err := findFlixlintPath(root, flag, c)
	if err != nil {
		return Launcher{}, err
	}
	return LauncherAt(p), nil
}

func findFlixlintPath(root, flag string, c Config) (string, error) {
	var tried []string
	for _, p := range []string{flag, os.Getenv("FGE_FLIXLINT"), os.Getenv("FLIXLINT_BIN"), abs(root, c.Flixlint), filepath.Join(root, "flixlint", "bin", "flixlint")} {
		if p == "" {
			continue
		}
		p = abs(root, p)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
		tried = append(tried, p)
	}
	if p := LookPath("flixlint"); p != "" {
		return p, nil
	}
	if entries, err := os.ReadDir(filepath.Join(root, "flixlint")); err == nil && len(entries) == 0 {
		return "", fmt.Errorf("flixlint/ が空です（submodule を取っていない）。git -C %s submodule update --init flixlint で取ってください", root)
	}
	return "", fmt.Errorf("flixlint が見つかりません（見た所: %s・PATH）。--flixlint <bin/flixlint> か "+
		"bin/lint-rules/refactor.local.json の \"flixlint\" で名指ししてください（https://github.com/ababup1192/flixlint）",
		strings.Join(tried, "・"))
}

// FindFlixJar は flix.jar を探す: 設定の flixJar → FLIX_JAR → engine の bin/flix.jar → flixlint の bin/flix-jar。
// 見つからなければ ""（flixlint に任せる）。
//
// WhyNot: flixlint に黙って任せないのは、索引の鍵に jar を入れるため（PATH の flix が替わっても古い索引を使わない）。
func FindFlixJar(root string, fl Launcher, c Config) string {
	for _, p := range []string{abs(root, c.FlixJar), os.Getenv("FLIX_JAR")} {
		if p != "" {
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				return p
			}
		}
	}
	if dir := hostEngineDir(root, "bin/flix.jar"); dir != "" {
		return abs(root, filepath.Join(dir, "bin", "flix.jar"))
	}
	if fl.Home != "" {
		if b, err := exec.Command(filepath.Join(fl.Home, "bin", "flix-jar")).Output(); err == nil {
			if p := strings.TrimSpace(string(b)); p != "" {
				return p
			}
		}
	}
	return ""
}

// LibraryMode は library の値（"true"・"false"・"auto"。空は auto）。JSON では true・false・"auto" と書く。
type LibraryMode string

func (m *LibraryMode) UnmarshalJSON(b []byte) error {
	switch s := strings.TrimSpace(string(b)); s {
	case "true", "false":
		*m = LibraryMode(s)
	case `"auto"`:
		*m = "auto"
	default:
		return fmt.Errorf("library は true・false・\"auto\" のどれか: %s", s)
	}
	return nil
}

var repositoryLine = regexp.MustCompile(`(?m)^\s*repository\s*=`)

// LibraryPubWhy は、ライブラリの pub の def を書き換えずに fix へ回す時の理由（旗の名前ごと）。
const LibraryPubWhy = "ライブラリ（fpkg で配る）の pub の名前: 使い手は索引の外にもいる（--allow-external で書く。外の使い手は直らない）"

// ExternalNote は --allow-external でライブラリの pub の名前を書いた時に添える 1 行。
const ExternalNote = "--allow-external: ライブラリの pub の名前を書いた。索引の外の使い手（fpkg を使うゲーム・templates）は直らない（make check-external か各ゲームの make check で確かめる）"

// IsLibrary は root が fpkg で配るライブラリか（設定の library。auto なら flix.toml に repository があるか）。
//
// WhyNot: engine の refactor.json に true と書かないのは、bin/lint-rules はゲームへ配られ、ゲームまで
// ライブラリ扱いになるため。パッケージとして出す物だけが flix.toml に repository を持つので、そこで見分ける。
func IsLibrary(root string, c Config) bool {
	switch c.Library {
	case "true":
		return true
	case "false":
		return false
	}
	data, err := os.ReadFile(filepath.Join(root, "flix.toml"))
	return err == nil && repositoryLine.Match(data)
}
