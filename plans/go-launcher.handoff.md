# go-launcher 引き継ぎメモ（担当 1 → 次の担当）

計画は `plans/go-launcher.md`（第 3 版。レビュー 2 で 83 点）。指摘は `go-launcher.review1.md`・`review2.md`。
worktree は `/Users/abab/Desktop/flixlint-goport`、branch は `ababup1192/go-launcher`、起点は v0.9.2（b0e91e2）。**push も tag もしていない。**

## 済んだ段とコミット

| commit | 中身 |
|---|---|
| 680553d | 計画 第 3 版（レビュー 2 の M1〜M4 と軽い S を入れた）と review1・review2 |
| fa8a9de | 段 0〜3 の大部分: `go/launch`・`go/cmd/flixlint`・`bin/flixlint` の sh・refactor の `Builder.Flixlint` → `Launcher`・flix.toml を 0.10.0 |
| c8d56fe | gofmt |

- **go/launch**（pub は `Options`・`Run`・`Version` の 3 つだけ）。ファイル: `launch.go`（Options・Run・newRun）、`run.go`（parse・validate・main・runCheck・runSpans・factsFailed）、
  `engine.go`（runLint・engineKey・compileErrors）、`cache.go`（cacheDir・socketName・classpath・fileID・contentHash・identify）、`resident.go`（residentClient・startServer・viaResident）、
  `shim.go`（prepareShim・shimStale）、`flixjar.go`（bin/flix-jar の移植）、`proc.go`・`proc_unix.go`・`proc_windows.go`（java の起こし方・128+n・server の切り離し）、`env.go`（Environ・lookPath）、`usage.go`。
- **golden**: `go/launch/testdata/golden/*.txt`（50 場面）。v0.9.2 の bash（bash 5.3）を偽の java の下で 1 回だけ流して取った。偽の java は test の実行ファイル自身
  （`golden_test.go` の `TestMain` → `fakeMain`）。取り直しは
  `go test ./launch -run TestGolden -count=1 -capture-bash=<bash5> -bash-script=~/.cache/fge-flixlint/0.9.2/src/bin/flixlint -bash-flix-jar=~/.cache/fge-flixlint/0.9.2/src/bin/flix-jar`
  （bash 5 は `/run/current-system/sw/bin/bash`）。**Go は 50 場面とも bash と同じ字**（engine の key と socket の名前・日付は normalize で伏せている）。
- **launch_test.go**: Version と flix.toml・socket-name.txt・cacheDir 5 通り・Windows の classpath・rulesModule・compileErrors（`&` 入り）・ドットファイル・意図した違い
  （値の無い旗 → 4・java 無し → 4・Home の版違い → 4・`--version` は Home を見ない・Dir ≠ cwd）・lookPath。
- **refactor**: `Launcher{Cmd, Home}`・`LauncherAt(path)`・`FindFlixlint` は Launcher を返す・`Options.Launcher`（在れば探さない）・envKey は Home の shim と flix.toml と実行ファイルの名前だけ・
  `flixlintVersion(Launcher)` は `Cmd + --version`・unuseduse と `LoadAst(dir, home)` も Launcher。test は `refactor/launcher_test.go`（3 本）。
- `cd go && go vet ./... && go test ./...` は緑（darwin）。`GOOS=windows go vet ./launch ./cmd/flixlint` も通る。
- `bin/flixlint` は `#!/bin/sh`（dash で `-n` と `--version`・symlink 経由の `--socket-name` を確かめた）。flix-refactor・flix-search の shim も一時ファイル → mv に直した。

## 次の段（まだしていない事）

1. **flixlint の JVM のテスト**（計画 §5.1）: `make test`・`make test-resolved`・`make test-resident`（bin/flixlint は今 sh → Go）。java は engine の devbox の
   `/Users/abab/Desktop/flix_game_engine/.devbox/nix/profile/default/bin` を PATH の前に。FLIX_JAR は `/Users/abab/Desktop/flix_game_engine/bin/flix.jar`（flix 0.80.0）、
   shim は `~/.cache/fge-flixlint/0.9.2/flixlint-shim-0.80.0.jar` を `FLIXLINT_SHIM` で渡すと scala-cli が要らない。**JVM は 1 本ずつ、終わるたびに `pgrep -fl java` で消えたのを見る。**
   落ちたら golden に無い場面なので、golden の場面を足してから直す。
2. **CI と文書**（§5.5〜5.7・§7.3）: `.github/workflows/ci.yml` の全 job に `actions/setup-go`（`go-version-file: go/go.mod`）、test の job で `make test-go`、
   macos-latest の job（`go test ./...` と、bash を外した PATH で `build/go/flixlint` を直に呼ぶ fixture 1 本）、windows の pwsh 直の step（`build\go\flixlint.exe`）。
   `release.yml` に `git ls-remote --tags origin "refs/tags/go/v$ver"` と `$GITHUB_SHA` の照合。Makefile の test に `dash -n bin/flixlint`（shellcheck はこの機械に無い）。
   README（英・日）の Installing・Usage・Layout に Go 1.26.5 以上と `go/launch`。計画 §3.3 の表に「build-jar に渡す flix.jar も Dir から解いた絶対パス」を 1 行足す（実装はそうしている）。
3. **engine の段 6**（計画 §4・§4.1）: engine の新しい worktree を立て、**最初に `make worktree-seed WT=<worktree>`**。go.mod は
   `replace github.com/ababup1192/flixlint/go => /Users/abab/Desktop/flixlint-goport/go`。engine の main には入れない。`engine/*.flix` は触らない。
   - 入口: `go/main.go` の `main()`（`--version` を拾う所の隣で `args[0] == "flixlint"` を拾い、直後に続く `--home DIR`（必須）・`--java PATH` だけを読んで外し、
     `launch.Run(ctx, Options{Home, Java, Stdout: os.Stdout, Stderr: os.Stderr}, rest)`。ctx と signal の送り直しは `go/cmd/flixlint/main.go` と `reraise_*.go` を写す）。
   - `go/internal/launcher/flixlint.go` の `LintFlixlint`: `shellrun.Command(<dir>/bin/flixlint, …)` を `exec.Command(l.Self, "flixlint", "--home", <dir>, "--java", <engine の java>, args…)` に、`l.wire` → `shellrun.Run` はそのまま。
   - `go/cmd_refactor.go` の `useEngineFlixlint`: `FGE_FLIXLINT`・`FLIXLINT_SHIM` の Setenv をやめ、`refactor.Options.Launcher = &refactor.Launcher{Cmd: [os.Executable(), "flixlint", "--home", dir, "--java", java], Home: dir}`。
     `useEngineJava` は残す。heavyRunner・withoutResident はそのまま。
   - `go/cmd_flixlint.go` の `prepareFlixlint`: clone の tag は `"v" + launch.Version`、置き場は `hooks.FlixlintDir(r, launch.Version)`（`go/internal/hooks/pkg.go` の FlixlintDir に版の引数を足す。呼び手は cmd_flixlint.go・flixlintpin/pin.go・fgeinstall/seed.go）。
     hooks.json の `flixlintVersion` が `launch.Version` と違えば止まり、計画 §4.1 の 1 行を言う。`flixlint-prepare` の `PATH=` の行は要らなくなる。
   - engine の go test: `bin/lint-rules/hooks.json` の `flixlintVersion == launch.Version`。hooks.json の `flixlintVersion` はまだ release が無いので、replace の間は 0.10.0 と書いて shimSha256 は 0.9.2 の jar の値のまま（shim の jar は版で中身が変わらない）にするか、test を一時 skip にするかを決める。
4. **測り**（計画 §6）: 前の数は下の表。後の数を、捨て回 3 回の後の 20 回の中央値で取る。shim 経由・Go 直・`fge-go flixlint`・`fge-go --version`・`sh -c :`・lint-flixlint 全体の壁時計。
   本物は `test/spans` の resolved と engine の typed の索引を交互に 5 回ずつ（±3%）。最後に `/usr/bin:/bin` だけの PATH（bash 3.2）で lint-flixlint と refactor の索引が通る事。

## 測った数（前・bash）

偽の java の下、bash 5.3、20 回の平均（中央値ではない。後の数と比べる前に bash 側も中央値で取り直すとよい）。

| 呼び方 | 偽の jar | 本物の jar（hash は cache 済み） |
|---|---|---|
| `--version` | 11.0 ms | ― |
| 索引だけ | 65.5 ms | 70.5 ms |
| lint | 72.4 ms | 85.0 ms |

- 本物の JVM: `test/spans`（7 ファイル）の resolved の索引 4.16 s。engine の typed の索引（845 ファイル）は facts の total 11.2 s。engine の resolved の索引は bash 3.2 で落ちていて測れない。
- 部品（レビュー 1 の荒い数）: `sh -c :` 約 9.5 ms、`fge-go --version` 約 18 ms。
- 後の数はまだ取っていない。手触り: `bin/flixlint --version`（組んだ後）は体感で数 ms〜十数 ms。

## 残った課題と注意

- golden は unix だけ（Windows は classpath とパスの字が違うので skip。classpath は単体テストで見る）。
- `contentHash` の鍵と engine の key は `%d`（bash の mac の `" %7d"` と違う）。切り替えた直後に 1 回作り直す（計画 §3.3）。
- `Options.Stdout/Stderr` に `*os.File` 以外を渡すと、子の 2 つの出力の順が入れ替わりうる（CLI と fge-go は os.Stdout を渡す）。
- golden の `openSocket` は `os.Chdir` を使う（test は並べない）。
- macOS の `/usr/bin/java` は JDK の無い入口（「Unable to locate a Java Runtime」で 1）。test の PATH に `/usr/bin` を入れる時は偽の java を先に置く。
- この担当は JVM を 1 本も残していない（段 0 の測りの 1 本だけ。終わったのを確かめた）。

## 担当 2 の追記（段 4・5: JVM のテストと CI・文書）

済み:
- `make test`・`make test-resolved`・`make test-resident` は新しい `bin/flixlint`（sh → Go）で全部緑。Go 側の直しは要らなかった（テストも緩めていない）。
  PATH が bash 3.2・python 3.9 を先に引くので、nix の bash 5.3 を先にした PATH（`/etc/profiles/per-user/abab/bin:/run/current-system/sw/bin`＋devbox の bin）と、
  最後の確かめの PATH（`build/b32`＝java と go の symlink だけの dir ＋ `/usr/bin:/bin`、bash 3.2.57）の両方で通した。
  `/usr/bin/java` は JDK の無い入口なので、java の symlink の dir を前に置く。
- `test/check-nobash.sh FLIX_JAR SHIM_JAR` を足した（PATH に java しか無い状態で `build/go/flixlint` を直に呼ぶ fixture 1 本）。macOS の job が使う。
- ci.yml: 全 job に setup-go・test の job に `make test-go`・windows に pwsh 直の step・macos の job。release.yml: setup-go と `git ls-remote` の tag 照合。
- Makefile の test に `dash -n bin/flixlint`・README（英・日）に Go 1.26.5 以上と go/launch・計画 §3.3 に 1 行。
- CI は動かしていない（push が無い）。YAML は ruby の YAML で構文だけ確かめた。pwsh の step は未実行（Windows が無い）。

残り: 次の担当は engine の段 6 と、上の「次の段」の 3・4（測り）。CI の初回の赤は push 後に見る（特に pwsh の step と macos の job）。
