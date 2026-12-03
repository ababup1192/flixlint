# go-launcher.md レビュー 1

点数: **72 / 100**

棚卸し（§1）はとても細かく、行番号との突き合わせでもほぼ漏れが無い。pub を 3 つに絞る・cwd も環境変数も書き換えない・常駐の client を Go で書き直さない、という線引きも良い。
減点した所は 4 つ。(1) cache の鍵の `wc` の字の決め方が実測と違う。(2) `Options` の形（Env・Dir）が子プロセスの環境と相対パスを決めきれていない。(3) engine 側の 2 つの呼び方に、fge-go の作り（出力を貯めてから返す・heavy の環境の渡し方・refactor の鍵）とぶつかる所がある。(4) テストと互換の部品が重く、13 h のうち 2〜3 h は削れる。

---

## 必須（M）

### M1. darwin の `wc -c` は `%8d` ではなく `" %7d"`。直すより、合わせるのをやめる

実測（この Mac の /usr/bin/wc）:

```
133184 バイト    → [  133184]
12345678 バイト  → [ 12345678]
123456789 バイト → [ 123456789]
bin/flix.jar     → [ 40265356]
```

BSD の wc は**先頭に必ず空白を 1 つ置き、その後ろを 7 桁の幅で詰める**。`%8d` だと 8 桁以上（flix.jar の 40 MB はちょうど 8 桁）で空白が付かず、jar_id も content_hash の鍵も bash とずれる。§1.5 の「実測 `[ 40265356]`」は 9 字で、`%8d` の説明と食い違っている。

それより大きいのは、A 案（bash を shim に替える）なら**ずれて困る相手がいない**こと。bash と Go を交互に使う期間は無い（旧 bash は test/legacy に残るだけ）。鍵がずれて起きるのは、切り替えの直後に hash を 1 回計算し直す（約 100 ms）ことと、engine.jar を 1 回組み直すことだけ。OS ごとに字を変えるコードは、両方を並べて使う期間が無い限り役に立たない。
→ **全 OS で `%d` にし、§3.2 の段落と §8.2 の「cache の鍵のずれ」を消す。**§3.3 の表に「切り替えた直後に hash と engine.jar を 1 回作り直す」を 1 行足す。差分テストも鍵を比べずに済む。

### M2. 相対パスはすべて `Options.Dir` から解く、と書く（`rm -rf` が絡む）

bash は `pwd` で動くので、`--build-dir`・`--rules`・`--limits`・`--spans`・`--facts-out`・`--shim`・`--flix-jar`・`--version-file`・SRC はどれも今いる所からの相対で通っている。Go は「cwd を変えない」ので、**Go 自身が触るファイル**（`rm -rf $engine/src`・`mkdir -p`・cp・`-f`/`-e` の検査・hash の cache・wanted/built-hash・build.log・`--version-file` の rm）は、すべて `filepath.Join(o.Dir, p)` で解かないといけない。java へ渡す argv は字のまま渡し、`cmd.Dir = o.Dir`（build-jar は `Dir/engine`）にする。

engine は LintFlixlint を同じプロセスで流す計画なので、fge-go の cwd と `l.Root` が違うと、`rm -rf build/flixlint/engine/src` が**fge-go の cwd の下で走る**。
→ §2 に「Go 側のファイル操作は Dir から解く・java の argv と die の字は渡された字のまま」と書き、単体テストに「Dir ≠ プロセスの cwd」の場面を足す。

### M3. `Env func(string) string` では子の環境を作れない

bash の子は環境を丸ごと受け継ぐ（JAVA_HOME・JAVA_TOOL_OPTIONS・PATH・TMPDIR など）。読むだけの口（func）からは一覧が取れないので、子の `cmd.Env` は結局 `os.Environ()` から作るしかない。そうすると、Env で差し込んだ値（test が入れた FLIXLINT_SHIM や PATH）と子が見る環境が別物になる。`exec.LookPath`（java・devbox・scala-cli）もプロセスの PATH を見るので、`Env("PATH")` と食い違う。
→ `Environ []string`（nil なら `os.Environ()`）に替える。読むのも、子へ渡すのも、LookPath 相当で PATH を引くのも、全部これ 1 つから。子の環境は「Environ ＋ lint の道だけ 7 つの FLIXLINT_*」と書く。

### M4. `fge-go flixlint` は register の口を通せない。FLIXLINT_HOME の渡し方も決まっていない

- fge-go の `main` は handler に `strings.Builder` を渡し、**終わってからまとめて書き出す**（main.go 239–245。cmd_flixlint.go の WhyNot にも「出力を貯めてから返す作り」とある）。`register("flixlint", …)` にすると、索引の `--verbose` も lint の行も終わるまで出ず、java の stdout/stderr はパイプ越しになって順も崩れる。
  → `--version` と同じく、**registry を引く前に** `args[0] == "flixlint"` を拾って `launch.Run(ctx, Options{Stdout: os.Stdout, …})` へ渡す、と書く。`--list` に出すかどうかも決める（隠すなら出さない）。
- 「`FLIXLINT_HOME` は subcommand へ環境変数で渡す」と「`os.Setenv` を止める」は両立しない。heavy の `runChild` は `os.Environ()` ＋ `childEnv`（FGE_HEAVY_LOCK）しか渡さず、Runner に環境を足す口が無い。
  → `FlixlintCmd = [exe, "flixlint", "--home", dir]` のように頭の引数で渡し、subcommand が自分で読んで外してから launch へ渡す（bash に無い旗なので、CLI の `bin/flixlint` には足さない）。Java の場所も同じ形で渡すか、subcommand が engine の java を自分で引く（`useEngineJava` の Setenv を残すのかどうかも書く）。

### M5. refactor に `FlixlintCmd` を足すなら、`b.Flixlint` を使う 3 か所も直す

`Builder.Flixlint` は 1 つのファイルのパスだという前提で、次の 3 か所が使っている。

- `envKey` → `shimFiles(b.Flixlint)`（index.go 688–698）は、そのファイルの**中身を全部読んで**鍵に入れ、`EvalSymlinks` の親の親を Home と見なして `shim/*.scala`・`flix.toml` を拾う。頭が fge-go のままだと、refactor を 1 回呼ぶたびに 23 MB の fge-go を読む。fge-go を組み直すたびに索引の鍵も変わる（全部の索引を作り直す）。しかも Home を取り違えるので、shim の版が鍵に入らない。
- `indexError` の字（index.go 449–452）は `flixlintVersion(b.Flixlint)` で `<path> --version` を流す。fge-go の版を flixlint の版として出してしまう。
- `FindFlixJar(root, b.Flixlint, …)` は fge-go の隣の `flix-jar` を探す（害は無いが無駄）。

→ `Options` に `FlixlintCmd []string` と `FlixlintHome string` を対で足す（または `Flixlint` を「頭の argv ＋ Home」の struct にまとめる）。鍵は `launch.Version` ＋ Home の `shim/*.scala`・`flix.toml` から作る。§2.1 にこの 3 か所を書き、refactor の test に「FlixlintCmd の時、鍵が実行ファイルの中身に左右されない」を足す。

### M6. LintFlixlint を同じプロセスで流すと、Windows の kill-on-close とシグナルの面倒を自分で持つことになる

今の LintFlixlint は `shellrun.Run` を通しているので、Windows では子を **kill-on-close の Job** に入れている（job_windows.go）。fge-go が殺されると java も消える。`launch.Run` を同じプロセスで呼ぶと、launch が起こす java はこの Job の外になり、fge-go が殺されても lint の JVM（resolved で 2 GB）が残る。Unix でも、ctx を `signal.NotifyContext` から作るのは cmd/flixlint の main だけで、engine の呼び手がそれをする、とはどこにも書いていない。
→ おすすめ: **lint-flixlint も refactor と同じ `fge-go flixlint` の子として、`shellrun.Run` で起こす**。engine 側の呼び方が 1 つになり、Job・シグナル・終了コードの扱いは今の部品がそのまま受け持つ。失うのは fge-go を起こす約 18 ms（下の実測）だけ。どうしても同じプロセスで流すなら、ctx の出どころと Windows の Job を launch の proc.go が持つ（`Options` に足さず、Run の中で子を Job に入れる）ことを §4 に書く。

### M7. CI に Go が無い

今の ci.yml には `setup-go` が 1 つも無く、`make test-go` も流していない。A 案にすると、`make test` → `bin/flixlint`（sh の shim）→ `go build` になる。ubuntu-latest と windows-latest に最初から入っている go が 1.26.5 より古ければ、`GOTOOLCHAIN=auto` が toolchain を取りに行き、遅くなるか落ちる。
→ test・windows・（足す）macos のすべての job に `actions/setup-go`（`go-version-file: go/go.mod`）を入れ、test の job で `make test-go`（go/launch の単体テストも入る）を流す。
→ Windows の実行ファイル名をそろえる。shim の `go build -o build/go/flixlint` は Windows でも `.exe` を付けないので、§5.5 の `build\go\flixlint.exe` と合わない。shim で `uname` を見て `.exe` を付けるか、pwsh の step の名前を shim に合わせる。

### M8. hooks.json と launch.Version が食い違った時、外のゲームで止まる

柱 1（実行時に版が違えば exit 4）と柱 2（engine の go test）は、engine のリポの中では効く。ところがゲームの bin/fge-go は engine から写され、prepareFlixlint は**ゲームの** hooks.json（`repoRoot()`）を読む。fge-go だけが新しくなって hooks.json が古いゲームでは、lint-flixlint も refactor の索引も exit 4 で止まる。柱 2 の「templates と games へ配る写し」は、今のリポの中には 1 つも無い（`flixlintVersion` を持つ hooks.json は `bin/lint-rules/hooks.json` だけ）。
→ どちらを正にするか決める。おすすめは、**flixlint の版を `launch.Version`（＝go.mod）1 つから引く**こと。prepareFlixlint は `"v" + launch.Version` を clone する。hooks.json には shim の jar の名前と sha256（release の後でないと分からない値）だけを残し、その sha256 も版ごとの表にする。そうすれば柱 2 の test は「hooks.json に launch.Version の行があるか」だけで済み、食い違いがそもそも起きない。hooks.json を正のまま残すなら、exit 4 の字に直し方（`make engine-upgrade` など、ゲームの hooks.json を上げる手）を入れる。

---

## 提案（S）

### 互換とテストを軽くする（見積もりを削る）

- **S1. 旧 bash の保存と `test/compare-launcher.sh` をやめ、Go の golden テストにする。** 偽の java は shell ではなく、`TestMain` が自分を偽の java として起こし直す Go の helper にする（argv・cwd・FLIXLINT_* を記録し、決めた番号を返す）。段 0 では bash を 1 回だけ流して、場面ごとの stdout・stderr・番号・java の記録を `go/launch/testdata/*.golden` に取り、bash はその場で消す。こうすれば bash 5 も test/legacy も要らず、同じテストが Linux・macOS・Windows の `go test` で流れる。M1 で鍵をそろえるのをやめれば、golden に OS ごとの違いもほぼ無い。**段 0 と段 3 で 1.5〜2 h 浮く**見込み。
- **S2. macOS の job は `go test ./...` と、bash を外した PATH で `build/go/flixlint` を直に呼ぶ fixture 1 本だけにする。** `make test-resolved` を 3.2 の下で流すと、test/run.sh（bash・配列）が自分で落ちるかもしれず、flixlint の確かめにならない。macOS の分は CI の時間が約 10 倍に数えられる点もある。
- **S3. 範囲を削る。** seed.go の「ついでの直し」は shim が残るので要らない（§4 から外す）。`go/internal/flixjar` へ寄せる件も、engine は Host の FindFlixJar（bin/flix.jar）で先に当たり bin/flix-jar まで行かないので、次の release へ回せる。ただし M6 のおすすめを採るなら、§2 の proc.go から Windows の Job の話は消える。
- **S4.** 柱 1（実行時の版の検査）は、CLI では Home と実行ファイルが同じリポから来るので、実際に効くのは engine の場合だけ。検査は引数を読んだ後に置き、`--version`・`-h`・`--socket-name` では見ないと書く（これらは Home が無くても答えられる）。

### 振る舞いの違い（§3.3 に足す・決める）

- **S5. java が無い時の番号。** bash は `java: command not found` を出して 127。常駐の道では 11 にならないので、素の道へ落ちずに 127 のまま抜け、索引の道では facts_failed(127) → 127 になる。Go の `exec` の誤りを何番にするか（127 のままか 4 か）を決めて、test を足す。
- **S6. stdin。** bash の子は端末の stdin を受け継ぐ。Go の `exec` は既定で null。`Options` に Stdin が無いので、null にするなら §3.3 に書く（この方が安全なのでおすすめ）。
- **S7. シグナルで落ちた時。** bash は、手前で動いていた子が SIGINT で落ちると、自分も SIGINT で落ち直す（呼び手からは signaled に見える）。Go の 128+n は exit code になる。make や heavy からの見え方が少し変わるので表に足す。cmd/flixlint が同じシグナルを自分に送り直す手もある。
- **S8. shim を組む時の `--jar "$flix_jar"`** は `cd $here` の後で読まれるので、相対の `--flix-jar` では組めない（bash の不具合）。Go では絶対パスにして渡し、表に書く。
- **S9. glob とドットファイル。** bash の `*.flix` は `.x.flix` を拾わないが、Go の `filepath.Glob` は拾う。src/Flixlint の cp と engine の key の両方で、先頭が `.` の名前を外す。
- **S10. Windows では jar_id と content_hash の鍵も変わる**（`/c/...` が `C:\...` になる）。表には root の行しか無いので、「切り替えた直後に 1 回組み直す」を 1 行足す。
- **S11.** `find "$here/shim"` は shim/ が無い所（release の tarball など）では stderr に 1 行出し、「新しい物は無い」と扱う。Go も「無い → 組まない」にそろえる。

### 実装の注意

- **S12.** 常駐の server は `exec.CommandContext` ではなく `exec.Command` で起こす（ctx が切れても殺さない）。`Setsid` で切り離すと heavy の process group への kill も届かなくなる。Windows の `DETACHED_PROCESS` は、親の Job から外れない（`CREATE_BREAKAWAY_FROM_JOB` を付けない限り）。engine は `--resident` を外しているので今は害が無いが、`--check` は bash の中で `resident=1` に固定される。engine がこの口を使うなら影響するので、使わないことを確かめて書く。
- **S13.** flix.jar の sha256 は `io.Copy` で流して計算する（同じプロセスの時に 40 MB を `ReadFile` しない）。
- **S14.** shim の初回の `go build` は、並べて走ると 2 本が同じ出力先へ書く。`go build -o "$exe.$$"` で組んでから `mv` する（flix-refactor の shim も同じ）。
- **S15.** go.mod のずれ（0.9.1 の pseudo-version）は、今は**害が無い**。a9f938c..b0e91e2 の間に go/ の差分は 0 本。§0 の「既に 1 つずれている」は事実だが、「link している refactor の中身は同じ」と書き添えると、急ぐ度合いを読み違えない。

### 重さの目標と測り方

- **S16. 見込みの数が実測と合わない。** この Mac で 10 回ずつ流した、ざっくりの値:
  - `/bin/sh -c :` は約 9.5 ms
  - `find go -name '*.go' -newer X -print -quit`（go/ に 208 ファイル・当たり無し）は約 21 ms
  - `bin/fge-go --version`（23 MB）は約 18 ms

  なので shim 経由は 30〜35 ms（`--version` は bash の 11 ms より**遅くなる**）、`fge-go flixlint` は 5 ms ではなく 18 ms 前後が下限になる。索引と lint（bash は 65〜85 ms）よりはどちらも速い。目標は「索引・lint の launcher の持ち分が bash の半分以下」のように、呼び方ごとの数で書く。shim の `find` は `go/launch go/cmd/flixlint go/internal go.mod` に絞れば軽くなる。
- **S17.** 測り方は 20 回の平均ではなく、捨て回を 3 回入れた中央値にする。比べる相手に `fge-go --version` と `sh -c :`（下限）を足す。JVM の本番の比較（交互に 5 回・中央値・最後に `pgrep`）は今のままで良い。

### release

- **S18.** 手順そのもの（`v0.10.0` と `go/v0.10.0` を同じ commit に打つ・push は人の了承の後・release の jar の sha256 を取り直してから engine の go get と hooks.json を同じ commit で上げる）は正しい。`go/v*` は release.yml の `v*` に当たらないので、2 回走ることも無い。足す物は 2 つ。
  1. release.yml か `make release` に「`go/v<版>` が同じ commit を指しているか」を見る 1 行を入れる（打ち忘れると engine が pseudo-version に戻る）。
  2. flixlint の `go test` に「`launch.Version` == flix.toml の version」を入れる（§2 に書いてあるが、M7 の CI で流れる所に置く）。
- **S19.** v0.10.0（minor）を推す理由は筋が通っている。nextcms は v0.4.0 に固定なので今回は影響しない。

---

## 見たもの

- 計画 `plans/go-launcher.md` の全文。
- `bin/flixlint`（382 行）を頭から終わりまで読み、§1 と行ごとに突き合わせた。§1 の行番号・条件・字はほぼ正しい。漏れていたのは、wc の字（M1）、java が無い時の 127（S5）、stdin（S6）、shim を組む時の相対の jar（S8）、ドットファイル（S9）、shim/ が無い時の find（S11）、bash がシグナルで落ち直す振る舞い（S7）。
- `bin/flix-jar`・`bin/flix-refactor`（shim の手本）・`go/go.mod`（外の依存 0・go 1.26.5）・`go/refactor/config.go`（FindFlixlint・FindFlixJar）・`go/refactor/index.go`（Builder・envKey・shimFiles・indexError・version）・`go/refactor/run.go`（Options・Shared）・`go/cmd/flix-refactor/main.go`・`go/cli/cli.go`。
- `test/` の一覧と `test/run.sh` が `bin/flixlint` を呼ぶ所。`Makefile`（test・test-resolved・test-resident・test-go・release）。`flix.toml`（0.9.2・flix 0.80.0）。tag（v0.9.2 まで。`go/v*` は無い）。
- `.github/workflows/ci.yml`（setup-go が無い・test-go を流していない・Windows は Git Bash）と `release.yml`（`v*` で発火・タグと flix.toml の版を照合）。
- `git diff a9f938c b0e91e2 -- go` は 0 本（S15）。
- engine: `go/cmd_flixlint.go`（prepareFlixlint・PATH の行）、`go/internal/launcher/flixlint.go`（LintFlixlint・shellrun.Run）、`go/internal/shellrun/run.go`・`job_windows.go`（kill-on-close の Job）、`go/cmd_refactor.go`（useEngineFlixlint の Setenv・useEngineJava・sharedServer・heavyRunner・withoutResident・runDirect）、`go/internal/heavy`（Hold・Setpgid・`-pid` へのシグナル転送・InterruptSignals・childEnv）、`go/main.go`（register が Builder に貯めて最後に書く・`--version` は registry の前で拾う）、`go/internal/flixlintpin/pin.go`、`go/go.mod`（flixlint は a9f938c の pseudo-version・go 1.26.5）、`bin/lint-rules/hooks.json` の flixlint 節（0.9.2・shim 0.80.0）、`mk/game.mk` の lint-flixlint、`go/internal/fgeinstall/seed.go` の seedFlixlint。
- 実測: BSD wc の字の幅（3 通り）、`sh -c :`・shim の find・`fge-go --version` の起動の秒（それぞれ 10 回）。java・flix・claude -p は起こしていない。go build / go test も流していない（計画の段なので要らなかった）。
- engine の .flix の名前は引いていない（このレビューは Go・sh・JSON・Makefile だけで足りた）。refactor は 0 回、.flix への grep も 0 回。

残したプロセス 0
