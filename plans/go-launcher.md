# bin/flixlint を Go へ移す計画 第 2 版（go/launch・go/cmd/flixlint）

- 起点: v0.9.2（b0e91e2。`git fetch` 後の origin/main と同じ commit。手元の main a9f938c は 0.9.1 で 5 commit 遅れ）
- branch: `ababup1192/go-launcher`（worktree `../flixlint-goport`）
- この段は計画だけ。.go・bin・engine には触らない。push・tag は人の了承の後。
- 第 2 版で直した所: レビュー 1（72 点）の M1〜M8 を全部、S は §10 の表のとおり。
- 第 3 版で直した所: レビュー 2（83 点・合格）の M1〜M4 と軽い S（§10.2）。

### 今回の目標の範囲

- **mac の bash 3.2 で動く**（`/usr/bin:/bin` だけの PATH で lint-flixlint と refactor の索引が通る）。
- **Windows は Git Bash があれば今と同じ**に動く。engine の 2 つの道は flixlint を起こす前に `bin/flix`（bash）を `FLIX_PRINT_JAR=1` で流して flix.jar の場所を引いている
  （`launcher/flixlint.go` の `flixJar`・`flixlintpin.FlixJar`）ので、Git Bash の無い Windows ではそこで止まる。flix.jar の場所を Go で引く口は engine の拡張の相談に当たるので、
  **次の候補として控えるだけ**にする（今回の `fge-go flixlint` と CLI の Go の実行ファイル自体は bash を要らない）。

## 0. なぜ

1. macOS の `/bin/bash` 3.2 は `set -u` の下で空の配列を `"${a[@]}"` と展開すると `unbound variable` で落ちる。
   bin/flixlint の 258 行（`facts_args=(... "${names_of[@]}" ... "${spans_opt[@]}" "${root_opt[@]}" "${offline[@]}" "${pkgs[@]}" ...)`）が
   それに当たる。`--rules` 無し（索引だけ）なら `names_of`、`--spans` 無し（lint だけ）なら `spans_opt`、ほとんどの呼び方で
   `root_opt` が空になるので、**3.2 ではほぼ全部の呼び方が落ちる**。`--check` も 258 行を通るので落ちる（`--resident-stop` だけは 250 行で先に抜ける）。
   - 手元で再現: `/bin/bash bin/flixlint --spans ... src` → `line 258: names_of[@]: unbound variable`、**exit 1**
     （「違反が在る」の 1 と見分けられない）。
   - engine の `build/refactor/index-resolved.log` にも同じ 1 行が残っている（`bin/fge refactor` の resolved の索引が作れていない）。
   - `/usr/bin/env bash` が何を拾うかは PATH の順で決まる。この機械のシェルでは `/bin/bash`（3.2）が先。
2. そのせいで `fge new` の産声の lint（lint-flixlint）と `bin/fge refactor` の索引が止まる。
3. Windows では Git Bash が無いと動かない（engine は `shellrun` で bash を探して起こしている）。
4. 索引を 1 回作るたびに bash を 1 本起こし、`sed`・`shasum`・`stat`・`wc`・`find`・`grep` を十数本 fork する（実測は §6）。

engine の `go/go.mod` は既に `github.com/ababup1192/flixlint/go`（refactor）を require しているので、同じ module に launcher を
入れれば fge-go はそれを link して bash 抜きで java を起こせる。

### 調べて分かった事

- engine の go.mod の flixlint は `v0.0.0-20261118130033-a9f938ce3ce1`（= 0.9.1 の commit）、hooks.json の `flixlintVersion` は `0.9.2`。
  版の字は 1 つずれているが、`git diff a9f938c b0e91e2 -- go` は 0 本なので **link している refactor の中身は同じで、今は害が無い**。
  これからは Go の launcher が Flix のソースを写すので、ずれると壊れる。§4.1 で版の正を 1 つにする。
- Go の module が repo の `go/` の下にあるので、Go から版で引くには `go/v0.9.2` の形の tag が要る。今は `v*` の tag しか無く、
  engine は pseudo-version で引いている（§7）。

## 1. bash がしている事の全部（bin/flixlint v0.9.2・382 行）

行番号は v0.9.2 の `bin/flixlint`。`~/.cache/fge-flixlint/0.9.2/src/bin/flixlint` と同じ中身（diff で確認）。

### 1.1 自分の置き場と版

| 行 | 中身 |
|---|---|
| 46–51 | `$0` が symlink なら `readlink` を辿る（相対の link は link の置き場から解く）。`here` = その親の親を `cd … && pwd`（**論理**パス。`-P` ではない）。WhyNot は submodule や release の展開先へ PATH の symlink で呼ばれる事 |
| 53 | `version` = `$here/flix.toml` の `^version *= *"(.*)"` に当たる行を**全部**（sed -n p）。当たりが 2 行なら改行入りになる |
| 145 | `flix_jar` が空で `$here/bin/flix-jar` が実行できれば、それを流した答え（`|| true`。**flix-jar の stderr の 2 行はそのまま出る**） |
| bin/flix-jar 全体 | `FLIX_JAR`（ファイルが無ければ空扱い）→ PATH の `flix` の実体（`readlink -f`）の `../share/java/flix/flix.jar` → `${FLIXLINT_ENGINE_ROOT:-$HOME/Desktop/flix_game_engine}/.devbox/nix/profile/default/bin/flix` の同じ所 → `$ENGINE_ROOT/bin/flix.jar`。無ければ 2 行を stderr、exit 127 |

### 1.2 引数（111–143）

| 引数 | 行 | 値 | 既定・環境変数 |
|---|---|---|---|
| `--flix-jar JAR` | 113 | 文字列 | `FLIX_JAR`（55） |
| `--rules FILE` | 114 | 文字列 | 空 |
| `--pkg FPKG`（繰り返し） | 115 | `--pkg X` を順に積む | — |
| `--jar JAR`（繰り返し） | 116 | `--jar X` を順に積む | — |
| `--stage S` | 117 | `typed`/`resolved`（150 で検査） | `typed` |
| `--today D` | 118 | 文字列（形は見ない） | 151: 空なら `date +%Y-%m-%d`（ローカル時刻） |
| `--limits P` | 119 | ファイルかディレクトリ | 空 |
| `--limits-base P` | 120 | 同上 | 空 |
| `--held` | 121 | `held=1` | `FLIXLINT_HELD`（80。値をそのまま） |
| `--facts-out DIR` | 122 | | 158: 空なら `$build_dir/facts` |
| `--spans FILE` | 123 | | 空 |
| `--build-dir DIR` | 124 | | `build/flixlint` |
| `--shim JAR` | 125 | | `FLIXLINT_SHIM`（68） |
| `--java-opts "…"` | 126 | 1 つの文字列。使う所で**引用無しの展開**（IFS で割れ、glob も効く） | `${FLIXLINT_JAVA_OPTS:--Xss32m -XX:MaxRAMPercentage=35}`（空も既定へ） |
| `--project-root DIR` | 127 | | 空 |
| `--offline` | 128 | | — |
| `--resident` | 129 | `resident=1` | `FLIXLINT_RESIDENT`（70。**`1` の時だけ**効く。`true` は効かない） |
| `--resident-stop` | 130 | | |
| `--check` | 131 | | |
| `--version-file FILE` | 132 | | |
| `--heap-mb N` | 133 | 数（156） | 空 |
| `--idle-minutes N` | 134 | 数 | `FLIXLINT_RESIDENT_IDLE`、無ければ 30（75。環境変数の値も 156 で検査される） |
| `--run-limit N` | 135 | 数 | 900 |
| `--timeout N` | 136 | 数 | 空 |
| `--socket-name ROOT IDENTITY` | 137 | **その場で**名前を出して exit 0（後ろの引数も検査も見ない）。引数が足りなければ die | |
| `--version` | 138 | **その場で** `flixlint <version>` を stdout、exit 0 | |
| `-h`/`--help` | 139 | **その場で** usage を stdout、exit 0 | |
| `--*`（他） | 140 | `flixlint: unknown option X` + usage を stderr、exit 4 | |
| それ以外 | 141 | SRC に積む | |

- 引数は左から読むので、`--version` の前の誤り（例: `--stage bogus --version`）は見ない（150 の検査は後）。Go も同じ順で読む。
- 値を取る旗に値が無い（`flixlint --rules`）時、bash は `set -u` の `$2: unbound variable` で **exit 1**。→ §3.3 で 4 に直す（意図した違い）。

### 1.3 検査（144–159）と die（87）

`die` は `flixlint: <msg>` を stderr、exit 4。usage（86）は**自分のファイルの 2 行目から `# Exit codes` の前の行まで**を `# ` を落として出す
（2–16 行。Go では同じ字を定数に持ち、golden と突き合わせる）。

| 行 | 条件 | 字 |
|---|---|---|
| 137 | `--socket-name` の引数が 2 つ無い | `--socket-name ROOT IDENTITY` |
| 146 | flix.jar が空かファイルでない（`-f`。symlink は辿る） | `--flix-jar JAR (or FLIX_JAR) must point at flix.jar` |
| 147 | stop・check でなく、`--rules` も `--spans` も無い | `--rules PATH/rules.flix is required (or --spans FILE for the index alone)` |
| 148 | `--rules` のファイルが無い | `rules file not found: $rules` |
| 149 | stop・check でなく SRC が 0 | `at least one source directory is required` |
| 150 | stage が typed/resolved でない | `unknown --stage $stage (typed or resolved)` |
| 152 | limits が在るのに無い（`-e`） | `limits file or directory not found: $limits` |
| 153 | `--limits-base` だけ | `--limits-base needs --limits` |
| 154 | limits-base が無い | `limits base file or directory not found: $limits_base` |
| 155–157 | heap-mb・idle-minutes・run-limit・timeout が空でも 0–9 だけでもない | `--heap-mb, --idle-minutes, --run-limit and --timeout take a whole number ($n)` |
| 159 | stop・check でなければ `mkdir -p $build_dir` | — |
| 169–172 | `--rules` の**最初の** `^[[:space:]]*(pub[[:space:]]+)?mod[[:space:]]+[A-Za-z0-9_.]+` の行の最後の語が `rules_mod`。無ければ die `$rules must declare a module (mod MyRules { pub def rules(): Flixlint.RuleSet = ... })`。コメントの中の `mod` も拾う（同じにする） |

### 1.4 shim の jar（174–199）

- `--shim`/`FLIXLINT_SHIM` があれば `-f` で確かめ、無ければ die `shim jar not found: $shim`（178）。
- 無ければ `$here/build/flixlint-shim.jar`。jar が無いか、`$here/shim` の下の `*.scala` に jar より**新しい**物が 1 つでもあれば組む（181。`find -newer` は再帰・mtime が厳密に大きい）。
  `$here/shim` が無い所（release の tarball など）では、find が stderr に 1 行出し、「新しい物は無い」扱いになる。
- 組む道具: `$here/devbox.json` が在り PATH に `devbox` が在れば `devbox run -- scala-cli`、なければ PATH の `scala-cli`、どちらも無ければ 3 行（189–191）を stderr、exit 4。
- `mkdir -p $here/build`、stderr に `flixlint: building the shim`、`(cd $here && scala-cli --power package shim --jar $flix_jar --library -o $shim -f >/dev/null)`（stdout は捨て stderr は流す）。落ちれば die `the shim did not build (scala-cli package shim)`。
  **`--jar "$flix_jar"` は `cd $here` の後で読まれるので、相対の `--flix-jar` では組めない**（bash の不具合）。
- **stop・check・索引だけでも組む**（identity に shim の hash が要るため）。

### 1.5 hash・mtime・cache_dir・socket（89–109・202–230）

| 行 | 名前 | 中身 |
|---|---|---|
| 90 | sha256 | `sha256sum`、無ければ `shasum -a 256`、先頭 64 字 |
| 91 | sha1 | `sha1sum`、無ければ `shasum`、先頭 40 字 |
| 94–99 | classpath | `uname -s` が MINGW/MSYS/CYGWIN なら `cygpath -w` した 2 つを `;` で、他は `:` で `$flix_jar` と `$shim` をつなぐ。WhyNot: `cygpath -wp "a:b"` にしない（`C:\…` の `:` で切れる） |
| 101 | socket_name | `printf '%s\n%s' ROOT IDENTITY | sha256 | cut -c1-16`（最後の改行は付けない。出力は 16 字 + 改行）。`test/resident/socket-name.txt` が全 client の答え |
| 103–109 | cache_dir | Darwin `$HOME/Library/Caches/flixlint`、MINGW/MSYS/CYGWIN `${LOCALAPPDATA:-$HOME/AppData/Local}/flixlint`、他 `${XDG_CACHE_HOME:-$HOME/.cache}/flixlint`（空も未設定と同じ） |
| 206 | mtime_of | GNU `stat -c %Y` → BSD `stat -f %m` → `unknown`（GNU を先にする WhyNot あり）。秒の整数 |
| 207 | jar_id | `"$flix_jar $(wc -c < $flix_jar) $(mtime_of $flix_jar)"`。`wc -c` の字は道具しだい: macOS の BSD wc は**頭に必ず空白を 1 つ置き、7 桁の幅で詰める**（`" %7d"`。実測 `[  133184]`・`[ 40265356]`・`[ 123456789]`）。GNU（Linux・Git Bash）は詰めない |
| 210–218 | content_hash | 鍵 = `sha256("$path $(wc -c) $(mtime)")` の先頭 32 字。`$cache/hash/<鍵>` が在れば 1 行目、無ければファイルの sha256 を計算し `<鍵>.$$` へ書いて `mv`（原子的に置く） |
| 225 | root | `pwd -P`（物理パス。Git Bash では `/c/...` の形） |
| 226 | identity | `flix=<content_hash flix.jar> shim=<content_hash shim>` |
| 227–228 | socket・server_log | `$cache/<socket_name>.sock`・同じ名前の `.log` |
| 230 | 長さ | `${#socket}` が 100 を超えたら `resident=0`・`socket=/nonexistent`（常駐を諦めて素で流す）。bash 3.2 の `${#}` は locale しだいで字数 |

### 1.6 常駐（resident）（231–250・272–294）

- **client**（232–236）: `java -XX:TieredStopAtLevel=1 -XX:+UseSerialGC -cp <classpath> flixlint.Resident client --socket S --root R --identity I --kind K [--timeout N] [--setting NAME=V]... <残り>`。
  `--setting` は 346 で積む（lint の時だけ。索引・check・stop では空）。
- **server を起こす**（237–246）: `opts=$java_opts`、heap-mb があれば ` -Xmx<N>m` を足す（`MaxRAMPercentage` より勝つ）。`mkdir -p $cache`。stderr に
  `flixlint: starting the resident server (log: $server_log)`。`java $opts -cp … flixlint.Resident server --socket … --root … --identity … --idle-minutes N --run-limit N </dev/null >>$server_log 2>&1 &`
  （待たない。bash が抜けても残る。lint の道では 345 で export した `FLIXLINT_*` を受け継ぐ）。
- **stop**（247–250）: `-S $socket` なら `resident_client stop`（出力も失敗も捨てる）。いつも exit 0。
- **via_resident**（277–294。`status` に答えを置く）:
  1. socket が在れば client を流す。無ければ 11。
  2. 12 なら `flixlint: the resident server stopped during the run; starting it again`。
  3. 「11 かつ resident=1」か 12 なら server を起こし、`--wait 60` を付けて client をもう 1 回。それも 12 なら
     `flixlint: the resident server stopped during the run again (log: …)`、lint は 11（素で流す）・他は 4。
  4. 13（`--timeout` 超え）は 4。
- **`--timeout` は常駐の client にだけ渡る**。常駐を使わない 1 回きりの JVM では**どこでも効かない**（今の振る舞い。Go も同じにする。§8 の「しない事」）。
- `--check` は bash の中で `resident=1` に固定される（300）。engine はこの口を使っていない（make check は flixlint の常駐を通らない。engine の go に `--check`・`--version-file`・`--resident-stop` を渡す所は 0 か所）。

### 1.7 3 つの道（296–382）

共通（252–258）: `engine=$build_dir/engine`。check 以外は `rm -rf $engine/src; mkdir -p $engine/src/Flixlint`（索引だけでも Names.flix の置き場を作る）。
`facts_args = --out $facts_out --names-out $engine/src/Flixlint/Names.flix [--names-of $rules] --stage S [--spans F] [--project-root D] [--offline] [--pkg X]... [--jar X]... SRC...`。

`facts_failed`（261–270）: 3 で `--pkg` が 0 本なら 3 行（265–267）を stderr。そして渡された番号で exit。

- **`--check`**（299–310）: `resident=1`、version-file を消し、`via_resident check [--version-file F]`。11 なら `java $java_opts -jar $flix_jar check`（今の所で）。その番号で exit。
- **索引だけ**（`--rules` 無し・314–325）: `via_resident spans <facts_args>`。11 なら `java $java_opts -cp <cp> flixlint.Facts <facts_args>`。0 でなければ facts_failed（どの番号でも通す。文言は 3 の時だけ）。0 なら exit 0。
- **lint**（328–382）:
  1. `$here/src/Flixlint/*.flix` → `$engine/src/Flixlint/`、`$here/src/Flixlint.flix` → `$engine/src/`、rules → `$engine/src/Rules.flix`、
     `$engine/src/Main.flix` = `def main(): Unit \ IO = Flixlint.Engine.lint(<rules_mod>.rules())` + 改行。glob の `*.flix` は先頭が `.` の名前を拾わない。
  2. key（338）= `LC_ALL=C` の下で `{ echo $jar_id; cat $engine/src/*.flix $engine/src/Flixlint/*.flix; } | sha1`（glob は C の並び。Names.flix はまだ無い）。
  3. settings（344）= `FLIXLINT_FACTS FLIXLINT_TODAY FLIXLINT_LIMITS FLIXLINT_LIMITS_BASE FLIXLINT_TIMING FLIXLINT_DUMP_REL FLIXLINT_HELD` の 7 つ。export し（以後の子は全部受け継ぐ）、`--setting` にも積む。
  4. `rm -f $engine/wanted-hash`。`lint_args = --engine $engine --engine-key $key <facts_args>`。`via_resident lint`、11 なら `java $java_opts -cp <cp> flixlint.Lint <lint_args>`。
  5. 答え: 10 → 組み直しへ。3・4 → facts_failed。他 → その番号で exit。
  6. 組み直し（368–380）: `$engine/flix.toml` に `[package]\nversion = "0.0.0"\nflix = "0.0.0"\n`。`rm -f built-hash`。
     `(cd $engine && java $java_opts -jar $flix_jar build-jar --no-install >build.log 2>&1)`。落ちたら
     `flixlint: the rules do not compile ($rules; the names come from $engine/src/Flixlint/Names.flix):` → build.log を `\r`→`\n`、
     空行・`[` で始まる行・`Found|Resolving|Downloading|  Running|Dependency resolution` で始まる行を落とし、`src/Rules.flix` を `$rules` に置き換え（sed。`&` は当たった字になる）、
     先頭 60 行を stderr → `flixlint: the whole compiler output is in $engine/build.log` → exit 2。
  7. 通れば `cp wanted-hash built-hash`、`java $java_opts -jar $engine/artifact/engine.jar`（最後の命令なのでその番号で exit）。

### 1.8 終了コード

| 番号 | 意味 | 出所 |
|---|---|---|
| 0 | 違反無し | Lint・engine.jar・Facts |
| 1 | 違反（ratchet が上限から外れたのも） | Lint・engine.jar |
| 2 | 規則が違う（規則が組めない＝379、allow が何にも当たらない・上限の規則が無い＝Java/Flix 側） | |
| 3 | ソースが組めない | Facts/Lint。facts_failed が文言を足す |
| 4 | 呼び方・環境の誤り | die・shim が組めない・常駐の 13・2 度目の 12（索引）・run-limit 超え（server） |
| 10・11・12・13 | 内部（組み直し要る・server 無し・server が消えた・timeout） | 外へは出さない（11 は素の道へ、他は上の表へ） |
| 127 | java が PATH に無い（`java: command not found`）。常駐の道でも 11 にならず素の道へ落ちない。索引の道では facts_failed(127) → 127 | bash |
| 他 | `set -e` で落ちた命令の番号（cp・mkdir など＝多くは 1）、bash の構文誤り（1）、java が signal で落ちた時は bash も同じ signal で落ち直す（呼び手からは signaled に見える） | §3.3 で整理 |

### 1.9 環境変数と stdin

- 読む: `FLIX_JAR` `FLIXLINT_SHIM` `FLIXLINT_JAVA_OPTS` `FLIXLINT_RESIDENT` `FLIXLINT_RESIDENT_IDLE` `FLIXLINT_TIMING` `FLIXLINT_DUMP_REL` `FLIXLINT_HELD`、
  `HOME` `XDG_CACHE_HOME` `LOCALAPPDATA` `PATH`（java・devbox・scala-cli・sha の道具）、bin/flix-jar 経由で `FLIXLINT_ENGINE_ROOT`。
- 子へ: 環境を**丸ごと**受け継ぐ（JAVA_HOME・JAVA_TOOL_OPTIONS・TMPDIR なども）。lint の道ではそれに上の 7 つの `FLIXLINT_*` を足す（export）。key の計算の中だけ `LC_ALL=C`。
- stdin: 子は端末の stdin を受け継ぐ（server だけ `</dev/null`）。

### 1.10 stderr に出す字（launcher が自分で出す物の全部）

87 の die（§1.3 の表）・140 unknown option + usage・189–191 scala-cli 無し・195 building the shim・197 shim が組めない・242 starting the resident server・
281 stopped during the run・289 stopped … again・265–267 sources do not compile・372/376/377 rules do not compile と log の頭。
加えて bin/flix-jar の 40–41 の 2 行（flix.jar が無い時、146 の die の前）。Java 側（client の busy・timeout の字、Facts・Lint の字）は launcher の外なので変わらない。

## 2. Go の形

```
go/launch/            package launch（library）
  launch.go           pub: Options・Run・Version（この 3 つだけ）
  args.go             引数を読む（§1.2・§1.3）
  usage.go            usage の字（bash の 2–16 行と同じ字）
  home.go             Home の版（flix.toml）・bin/flix-jar の移植（launch の中だけで使う）
  cache.go            cache_dir・content_hash（io.Copy で流して計算）・mtime・jar_id
  socket.go           socket_name・classpath・長さの検査
  resident.go         client を起こす・server を起こす（切り離して）・stop・via_resident の状態の流れ
  engine.go           規則の engine の src を並べる・key・build-jar・log の濾し
  shim.go             shim の jar の鮮度と scala-cli
  proc.go             子を起こす口（ctx・終了コード・stdin は null）
go/cmd/flixlint/main.go   薄い main
```

```go
// Options は 1 回の flixlint の呼び出しの外回り。プロセス全体の状態（cwd・環境変数・os.Stdout）を読まずに済むよう、全部ここで受ける。
type Options struct {
    Home    string   // flixlint のソースの置き場（flix.toml・src/Flixlint*.flix・shim/・devbox.json）
    Dir     string   // 走らせる所（bash の pwd）。root はこれを EvalSymlinks した物
    Environ []string // 環境（nil なら os.Environ()）。読むのも、子へ渡すのも、PATH から java・devbox・scala-cli を引くのも全部これ 1 つから
    Java    string   // java の実行ファイル（空なら Environ の PATH から "java" を引く）
    Stdout, Stderr io.Writer // *os.File ならそのまま子へ渡す（出る順と端末の判定を保つ）
}
func Run(ctx context.Context, o Options, args []string) int
const Version = "0.10.0"     // 版の正（§4.1）。flix.toml の version と go test でそろえる
```

- **pub は 3 つ**。終了コードの定数・socket_name・content_hash は出さない（呼び手は番号をそのまま返すだけ）。test は同じ package の `_test.go` から非 pub を引く。
- **相対パスは全部 `Dir` から解く**: Go が自分で触るファイル（`rm -rf $engine/src`・`mkdir -p`・cp・`-f`/`-e` の検査・`--version-file` の rm・
  wanted/built-hash・build.log・flix.toml・Main.flix・hash の cache・Home の外の rules の読み）は `filepath.Join(o.Dir, p)`（絶対ならそのまま）。
  **java へ渡す argv と die の字は渡された字のまま**にし、子は `cmd.Dir = o.Dir`（build-jar だけ `Dir/<build-dir>/engine`）で起こす。プロセスの cwd は読まない・変えない。
  例外は shim を組む時の `--jar`: bash の不具合（§1.4）を直すため、Dir から解いた絶対パスを渡す（§3.3）。
- **環境**: 子の `cmd.Env` は「`Environ` ＋ lint の道だけ 7 つの `FLIXLINT_*`」。os.Setenv はしない。
- **glob**: `src/Flixlint/*.flix` の写しと key の並びでは、先頭が `.` の名前を外す（bash の glob と同じ）。並びはバイト順（`LC_ALL=C` と同じ）。
- **stdin** は子に null を渡す（§3.3）。
- **子の起こし方**: `exec.CommandContext`。ctx が切れたら SIGTERM、`WaitDelay` 後に kill。`Stdout`/`Stderr` が `*os.File` の時は fd をそのまま子へ渡す
  （Go がパイプで写すと stdout と stderr の順が入れ替わる）。java が signal で落ちたら Run は `128+n` を返す（Go の `ExitCode()` は -1 なので変換する）。
  java が見つからない・起こせない時は `flixlint: cannot run java: <OS の誤り>`、exit 4（§3.3）。
- **常駐の server** は `exec.Command`（ctx を付けない。呼び手の ctx が切れても殺さない）で起こし、Unix は `Setsid`、Windows は `CREATE_NEW_PROCESS_GROUP|DETACHED_PROCESS`。
  `Start` の後 `Release` して待たない。stdin は null、stdout/stderr は log へ追記。`Setsid` で切り離すので heavy の process group への kill も届かない
  （それが狙い: server は次の呼び出しのために残る）。Windows の `DETACHED_PROCESS` は親の Job からは外れない（`CREATE_BREAKAWAY_FROM_JOB` を付けない）ので、
  Job の中から起こすと親と一緒に消える。engine は `--resident` を外し `--check` も使わない（§1.6）ので、今は害が無い。
- **Home の版の検査**: 引数を読んだ**後**に置く。`--version`・`-h`・`--socket-name` は Home の中身が無くても答えるので見ない。
  それ以外で `Home/flix.toml` の version が `Version` と違えば exit 4（`flixlint: the sources in HOME are X but this launcher is Y`）。
  CLI では Home と実行ファイルが同じリポから来るので実際に効くのは engine の場合（cache の src が別の版の時）だけ。
- **cmd/flixlint の main**:
  - Home は `FLIXLINT_HOME`（bin/flixlint の shim が渡す）→ 無ければ `os.Executable()` を EvalSymlinks した物の `../..`（`build/go/flixlint` の 2 つ上）に flix.toml があればそこ。どちらも無ければ exit 4。
  - ctx は `signal.NotifyContext(SIGINT, SIGTERM)`（PID で止められても java を残さない。bash は PID で止められると java を残した）。
  - main が自分で SIGINT・SIGTERM を受けて Run が戻った時は、handler を戻して**同じ signal を自分に送り直す**（Unix）。make や heavy からは bash の時と同じく signaled に見える。Windows は番号のまま。

### 2.1 refactor の package の手直し（同じ release に入れる）

**`Builder.Flixlint string` を `Builder.Launcher` に置き換える**（二股は作らない。`b.Flixlint` の欄が無くなるので、使う所の漏れはコンパイラが拾う）。

```go
// Launcher は索引と lint を流す flixlint の起こし方。
type Launcher struct {
    Cmd  []string // 頭の argv（bin/flixlint なら [path]、engine なら [fge-go, "flixlint", "--home", HOME, "--java", JAVA]）
    Home string   // その flixlint のソースの置き場（shim/*.scala・shim/AstNames.scala・flix.toml・bin/flix-jar）
}
```

- `FindFlixlint` は `Launcher{Cmd: [path], Home: <EvalSymlinks(path) の親の親>}` を返す。
- `refactor.Options.Launcher` が在れば `FindFlixlint` を呼ばずにそれを使う（engine のゲームは submodule も PATH の flixlint も無いので、呼ぶと先に止まる）。

| 所 | 今 | 直した後 |
|---|---|---|
| run.go の `FindFlixlint` | 見つからなければ exit 2 | `Options.Launcher` が在れば呼ばない |
| `envKey` → `shimFiles(b.Flixlint)` | そのファイルの中身を全部読み、親の親の `shim/*.scala`・`flix.toml` | `Launcher.Home` の `shim/*.scala`・`flix.toml` と `Launcher.Cmd[0]` の名前だけ。**実行ファイル（23 MB の fge-go）の中身は読まない** |
| `version()`・`indexError` | `<path> --version` | `Launcher.Cmd + --version`（engine の口も `--version` に答える） |
| index.go の字（版が足りない時） | `b.Flixlint` のパス | `Launcher.Cmd` を空白でつないだ字 |
| `Load` と unuseduse.go の `cmd` の頭 | `[b.Flixlint]` | `Launcher.Cmd` |
| rewrite.go → generic.go の `loadAstNames(b.Flixlint)` | 親の親の `shim/AstNames.scala` | `Launcher.Home` の `shim/AstNames.scala` |
| `ChooseFlixJar`・`FindFlixJar` | flixlint の隣の flix-jar | `Launcher.Home` の `bin/flix-jar` |
| run.go の `a.flixlint != "" \|\| FGE_FLIXLINT` で Shared の shim を捨てる所 | engine は FGE_FLIXLINT を Setenv していたので、ここで捨てていた | engine が Setenv をやめると Shared の shim（hooks.json の版＝同じ版）が使われる。害は無い（振る舞いの違いとして書く） |

refactor の test に「Launcher の時、FindFlixlint を呼ばない」「鍵が実行ファイルの中身に左右されない」「unused-use と AstNames も Launcher の Cmd・Home を使う」を足す。

## 3. 互換

### 3.1 bin/flixlint は薄い POSIX sh の shim（決定: A 案）

- flix-refactor と同じ形。`#!/bin/sh`、配列・`local`・`[[` を使わない（`shellcheck -s sh` を Makefile の test に足す）。
- symlink を辿って here を出す（今の 46–51 行の WhyNot を保つ）。
- 出力先は `build/go/flixlint`、`uname -s` が MINGW/MSYS/CYGWIN なら `build/go/flixlint.exe`。
- 鮮度は `find go/launch go/cmd/flixlint go.mod -newer "$exe" -print -quit`（go/ 全体 208 ファイルを見ると約 21 ms なので、launcher が使う所に絞る。
  `go/internal` は今は無い。足したらここにも足す）。
- 組む時は `go build -o "$exe.$$" ./cmd/flixlint && mv "$exe.$$" "$exe"`（並べて走った 2 本が同じ出力先へ書かない）。flix-refactor・flix-search の shim も同じ形に直す。
- `FLIXLINT_HOME=$here exec "$exe" "$@"`。
- 新しく要る物は **Go 1.26.5 以上**（module に外の依存は無いので offline で組める）。submodule で使うのは nextcms だけ（v0.4.0 に固定・devbox に go 1.27）。
- 旧 bash は残さない（レビュー S1）。振る舞いの手本は段 0 で 1 回だけ取る golden（§5）。

### 3.2 字まで同じにする範囲

引数・stdout・stderr・終了コード・書くファイル（engine/src の並び・flix.toml・Main.flix・wanted/built-hash）・java へ渡す argv と
`FLIXLINT_*` の環境・socket の名前、を v0.9.2 の bash と**同じ**にする（golden で確かめる）。usage の字も同じ。

cache の鍵（content_hash の鍵・engine の key）に入る `wc -c` の字は**全 OS で `%d`**（詰めない）にする。bash と Go を並べて使う期間が無いので、
OS ごとに字を合わせる部品は作らない。ずれて起きるのは切り替えの直後の 1 回だけ（§3.3）。socket の名前は wc を使わないので変わらない。

### 3.3 意図して変える所

| 今（bash） | Go | 理由 |
|---|---|---|
| 値の無い旗（`--rules` だけ）で `unbound variable`、exit 1 | `flixlint: --rules needs a value`、exit 4 | 1 は「違反が在る」。呼び方の誤りは 4 の決まり |
| bash 3.2 で 258 行が落ちて exit 1 | 動く | 今回の目的 |
| `set -e` で cp・mkdir などが落ちると、その番号（多くは 1） | `flixlint: <何を>: <OS の誤り>`、exit 4 | 同上 |
| java が PATH に無いと 127（常駐の道でも素の道へ落ちない） | `flixlint: cannot run java: …`、exit 4 | 4 の決まり（「no flix.jar, no scala-cli」と同じ種類の環境の誤り）。127 を見ている呼び手は無い |
| 子は端末の stdin を受け継ぐ | null | lint・索引・build-jar は stdin を読まない。開いたまま渡すと、読みに行く子（REPL に落ちた flix など）が止まる |
| java が signal で落ちると bash も同じ signal で落ち直す | library の Run は 128+n を返す。cmd/flixlint は自分が signal を受けた時だけ同じ signal を自分に送り直す | 呼び手（make・heavy）からの見え方を bash に近づける。engine からは子のプロセスとして同じに見える |
| `--java-opts` を引用無しで展開（glob も効く） | 空白で割るだけ（`strings.Fields`）。glob はしない | 旗に `*` を書く人はいない。glob が効く方が事故 |
| shim を組む時、相対の `--flix-jar` は `cd $here` の後で読まれて組めない | Dir から解いた絶対パスを渡す | bash の不具合 |
| shim を組む時に渡す flix.jar（build-jar の引数）も | 同じく Dir から解いた絶対パス | 上と同じ不具合（相対のまま `cd $here` の後で読まれる） |
| 規則のパスに `&`・`@` があると log の置き換えが崩れる（sed） | 文字どおり置き換える | 崩れた字を写す理由が無い |
| socket の長さを `${#socket}`（locale しだいで字数）で 100 と比べる | バイトで 100 と比べる | Unix socket の上限はバイト |
| cache の鍵の `wc -c` の字が mac では `" %7d"` | 全 OS で `%d` | 並べて使う期間が無い。**切り替えた直後に flix.jar・shim の hash を 1 回計算し直し（約 100 ms）、engine.jar を 1 回組み直す（数秒〜十数秒）** |
| Git Bash の root・jar_id・content_hash の鍵は `/c/...` の字から | `C:\...` の字から | Windows の Go に `/c/` の字は無い。socket の名前が変われば別の server になるだけ（Windows の常駐は使っていない）。**jar_id と hash の鍵も変わるので、切り替えた直後に 1 回組み直す** |
| `$here/shim` が無いと find が stderr に 1 行出す | 何も出さず「組まない」 | 出る 1 行は意味の無い誤り。扱い（新しい物は無い）は同じ |

## 4. engine からの呼び方（1 つにする）

変えるのは fge の道具（Go）だけで、`engine/*.flix` は触らない。

- **fge-go に `flixlint` の口を足す**。`register` は通さない: fge-go の main は handler に `strings.Builder` を渡して**終わってからまとめて書く**ので
  （main.go 239–245）、lint の行も索引の `--verbose` も終わるまで出ず、java の出力の順も崩れる。そこで `--version` と同じく、**registry を引く前に**
  `args[0] == "flixlint"` を拾い、`launch.Run(ctx, Options{Stdout: os.Stdout, Stderr: os.Stderr, …}, rest)` の番号で `os.Exit` する。
  `--list` には出さない（呼ぶのは fge-go 自身だけ）。ctx と signal の送り直しは cmd/flixlint の main と同じ部品（launch の非 pub の helper を cmd 側に写さず、
  `go/launch` の中の小さな関数を cmd/flixlint と fge-go の両方が使えるよう、pub を 1 つ足すかは段 6 で決める。足さずに 10 行を写す方を先に試す）。
- **頭の引数**: `fge-go flixlint --home DIR [--java PATH] <flixlint の引数>`。`--home`・`--java` は **`flixlint` の直後に続く間だけ**読んで外し
  （後ろの flixlint の引数に同じ字が出ても食べない）、`Options.Home`・`Options.Java` に入れる。**`--home` は必須**（呼ぶのは fge-go 自身だけ）。
  無い・値が無い時は exit 4。bash に無い旗なので bin/flixlint（CLI）には足さない。
- `useEngineFlixlint` の `FLIXLINT_SHIM` の Setenv も要らなくなる（Shared の shim が同じ版の jar を渡す）ので消す。
- **lint-flixlint**（`internal/launcher/flixlint.go` の `LintFlixlint`）: `shellrun.Command(<dir>/bin/flixlint, args…)` を
  `exec.Command(l.Self, "flixlint", "--home", <cache>/src, "--java", <engine の java>, args…)` に替え、今と同じ `l.wire` → `shellrun.Run` で起こす。
  Windows の kill-on-close の Job・signal・終了コードの扱いは今の部品がそのまま受け持つ。`prepareFlixlint` の `PATH=` の行と `withEnv` は要らなくなる。
- **refactor の索引**（`cmd_refactor.go`）: `useEngineFlixlint` は `os.Setenv("FGE_FLIXLINT", …)` を止め、
  `refactor.Options.Launcher = {Cmd: [os.Executable(), "flixlint", "--home", HOME, "--java", JAVA], Home: HOME}` を渡す。heavy の子として起こす形
  （heavyRunner → heavy.Hold → runChild の process group・signal の転送・Job）は今のまま。`withoutResident` もそのまま効く。
  `useEngineJava` の Setenv は残す（索引の後の確かめ・`bin/fge check` など flixlint 以外の子も PATH の java を使うため）。flixlint には `--java` で直に渡す。
- 起こすのは fge-go の 1 本（実測で約 18 ms）。bash と十数本の fork は無くなる。
- submodule を持つゲーム（`flixlint/bin/flixlint` がある）は今どおりその shim（→ そのゲームの版の Go）を使う。`FGE_FLIXLINT`・`FLIXLINT_BIN`・`--flixlint` の名指しも今どおり効く。

### 4.1 版の正は `launch.Version` 1 つ

go.mod の `github.com/ababup1192/flixlint/go` の版（＝ `launch.Version`）を、flixlint の版の**ただ 1 つの正**にする。**hooks.json の形は今のまま**
（`flixlintVersion`・`shimJar`・`shimSha256`。seed・stageengine・rules.go の検査・Legacy の受け皿はどれも触らない）。

- `prepareFlixlint` は `"v" + launch.Version` の tag を clone する。cache の置き場は `hooks.FlixlintDir(r, version)`（版を引数で渡す形に替える）で `<cacheDir>/<launch.Version>`。
- hooks.json の `flixlintVersion` は「`launch.Version` と同じか」を見るだけに使う。違えば `flixlint-prepare` が止まり、直し方を 1 行で言う:
  `hooks.json の flixlint.flixlintVersion（X）が fge-go の flixlint（Y）と違います。engine 側で make engine-upgrade（または sync-agents）を流して hooks.json を上げてください`。
- engine の go test（`internal/flixlintpin`）は「`bin/lint-rules/hooks.json` の `flixlintVersion == launch.Version`」を見る。
- 表の形（版ごとの shims）と、古い形と新しい形を両方読む受け皿は作らない（fge-go と hooks.json は同じ手順で一緒に届くので、1 つの hooks.json に複数の版を持つ得を使わない）。

## 5. テスト

1. **今のテストを緑のまま**: `make test`・`make test-resolved`・`make test-resident`・`make test-go`・`test/check-*.sh`・`compare-old.sh` は
   全部 `bin/flixlint` を呼ぶので、shim → Go に替わったまま流す。期待の字は今のまま。
2. **偽の java**（**test の実行ファイル自身**。`TestMain` が環境変数 `FLIXLINT_FAKE` を見て偽の java として振る舞う）: argv・cwd・`FLIXLINT_*` を 1 行ずつ記録し、場面ごとに決めた番号を順に返す
   （必要なら決めた字を stdout/stderr に出し、`wanted-hash`・`artifact/engine.jar` の空ファイルも置く）。偽の scala-cli・devbox は同じ実行ファイルを一時ディレクトリへその名前で写す。
   test は `Options.Java` と `Options.Environ` の PATH でそれを指す。test の中の go build も、余分な main の package も、shell の台も作らない。
3. **golden**（`go/launch/testdata/*.golden`）: 段 0 で一度だけ、v0.9.2 の bash（bash 5）を偽の java の下で場面ごとに流し、
   stdout・stderr・番号・java の記録・build-dir の木（名前と中身）を取る。engine の key と hash の cache の名前は `<KEY>` に置き換えて取る（§3.2 で字を変えるため）。
   bash はその場で使うだけで、リポには残さない。場面:
   索引だけ・lint（Lint が 0/1/2/3/4/10 を返す、10 の後 build-jar が通る/落ちる）・limits/held/today・`--pkg` 有り無しの 3・
   常駐（socket 無し、resident=1 で 11→起こす→0、12→12 を lint と索引で、13）・stop・check（11 → 素の flix check）・die の全部・
   shim の組み直し（scala-cli 有り無し・devbox 有り）・symlink から呼ぶ・`FLIXLINT_JAVA_OPTS` 空・usage・`--socket-name`。
   §3.3 の意図した違いの場面は golden を取らず、Go の期待の字を test に直に書く。
4. **go/launch の単体テスト**（JVM 無し・秒以内・Linux・macOS・Windows の `go test` で同じ物が流れる）:
   - 引数の表（§1.2）と die の全部（§1.3）。`--version`・`-h`・`--socket-name` がその場で抜け、Home の版の検査を通らない事。
   - **`Dir` がプロセスの cwd と違う場面**: rm・mkdir・cp・hash の cache・build.log が Dir の下にでき、cwd の下に何もできない事。java の argv の字は渡したまま。
   - **Environ**: 差し込んだ PATH から偽の java・scala-cli を引き、子の環境は Environ ＋ 7 つの `FLIXLINT_*`（lint の道だけ）。
   - socket_name = `test/resident/socket-name.txt`（日本語のパスも）。cache_dir を GOOS と Environ を差し込んで 3 通り（`LOCALAPPDATA` 空・`XDG_CACHE_HOME` 空も）。
   - **Windows の classpath**: GOOS=windows で `C:\a b\flix.jar` と `C:\x\shim.jar` が `;` でつながり、`:` で切れない事。
   - content_hash の鍵（`%d`）、cache が在れば読むだけ、書く時は一時ファイル → rename。engine の key の固定の値。glob が `.x.flix` を拾わない事。
   - rules_mod の正規表現（`pub mod`・行頭の空白・コメントの中・無い時）。build.log の濾し（固定の log → 期待の字。CR・`[` の行・Downloading・`&` 入りのパス）。
   - via_resident の状態の流れ（起こした回数・`--wait 60`・出した字・最後の番号）。java が無い時の 4。stdin が null。
   - `launch.Version` == `flix.toml` の version（M7 の CI の `make test-go` で流れる）。
5. **bash 無しで動く事**: macOS の CI job（`macos-latest`）は `go test ./...` と、PATH から bash を外して（`/bin` を抜き java と go だけ足す）
   `build/go/flixlint` を直に呼ぶ fixture 1 本（resolved）だけ。test/run.sh は bash・配列で書かれているので 3.2 の下では流さない
   （flixlint の確かめにならず、macOS の CI の時間は約 10 倍に数えられる）。258 行の場面（索引だけ・lint だけ・`--check`）は単体テストに固定する。
6. **Windows**: 今の windows の job（Git Bash から bin/flixlint → shim → `build/go/flixlint.exe`）に加え、`shell: pwsh` の step で `build\go\flixlint.exe` を直に呼んで同じ 2 本（fixture・examples）。
   MSYS が引数と環境変数のパスを変換する件（§8.2）を、2 通りで同じ報告になる事で押さえる。
7. **CI に Go を入れる**: test・windows・macos の全 job に `actions/setup-go`（`go-version-file: go/go.mod`）を入れ、test の job で `make test-go` を流す
   （今の ci.yml には setup-go も test-go も無い。入れないと、shim の `go build` が runner の古い go で `GOTOOLCHAIN=auto` の取りに行きになる）。
8. **refactor の test**: §2.1 の 2 つ。

## 6. 重さ

### 6.1 今の数（2026-12-04・M 系 Mac）

測り方（第 1 版）: PATH の先頭に「argv を記録して 0 で抜ける偽の java」を置き、bash 5.3 で 20 回流した平均。java を起こす直前までの launcher の持ち分だけが出る。

| 呼び方 | 偽の jar（1 KB） | 本物の jar（flix.jar 40 MB・shim。hash は cache 済み） |
|---|---|---|
| `--version` | 11.0 ms | ― |
| 索引だけ（`--spans`） | 65.5 ms | 70.5 ms |
| lint（`--rules`） | 72.4 ms | 85.0 ms |

部品の下限（レビュー 1 の実測・10 回）: `/bin/sh -c :` 約 9.5 ms、`find go -name '*.go' -newer X -print -quit`（208 ファイル）約 21 ms、`bin/fge-go --version`（23 MB）約 18 ms。

- flix.jar の sha256 を初めて計算する時は +97 ms（2 回目からは cache）。
- 本物の JVM（1 本ずつ）: flixlint の `test/spans`（7 ファイル）の resolved の索引は 4.16 s（facts の total 4.0 s）。
  engine の typed の索引（845 ファイル）は facts の total 11.2 s（`spans-typed.key` は 11.4 s）。engine の resolved の索引は今 258 行で落ちていて測れない。
- launcher の持ち分は索引の時間の 1〜2%。

### 6.2 目標（呼び方ごと）

| 呼び方 | bash（今） | 目標 | 見込みの内訳 |
|---|---|---|---|
| shim 経由の索引・lint（`bin/flixlint`） | 65〜85 ms | **35 ms 以下（bash の半分以下）** | sh 約 10 ms ＋ 絞った find（数 ms）＋ Go の起動と仕事（数 ms） |
| shim 経由の `--version` | 11 ms | 30 ms 以下（**bash より遅くなる**。毎回の find の分。呼ぶのは refactor の版の検査だけで、§2.1 で engine からは呼ばなくなる） | |
| `fge-go flixlint` の索引・lint（engine） | 65〜85 ms（bash を起こしていた） | **25 ms 以下** | fge-go の起動 約 18 ms ＋ 仕事 |
| Go の実行ファイルを直に | ― | 10 ms 以下 | |
| 索引・lint の全体の時間 | 4.16 s・11.2 s | 差が揺れの中（±3%） | |
| **lint-flixlint 全体の壁時計**（偽の java の下・`fge-go flixlint-prepare` と `bin/flix` を含む） | 前後を測る | 悪くならない | prepare を同じプロセスへ寄せるかは数を見てから（今回はしない） |

### 6.3 測り方

- 起動: 偽の java の下で、捨て回を 3 回入れてから 20 回の**中央値**。`fge-go --version` は中央値で取り直して下限として並べる。比べる相手に `sh -c :`（下限）と `fge-go --version` を並べる。
  呼び方は bash 5（段 0 の golden を取る時に 1 回だけ）・shim 経由・Go 直・`fge-go flixlint` の 4 通り。
- 本物: `test/spans` の resolved と engine の typed を、切り替えの前（bash 5 で）と後（Go）で交互に 5 回ずつ、1 本ずつ、中央値。
  engine の typed は `bin/fge refactor … --rebuild` の `[refactor]` の秒も控える。JVM は 1 本ずつ起こし、終わりに `pgrep -fl java` で残りが無い事を見る。

## 7. release の手順（push と tag は人の了承の後）

1. **版は v0.10.0**。CLI と出力は同じだが、submodule で使う人に **Go 1.26.5 以上が新しく要る**。0.x の semver では要件が増える変更は minor で知らせる。
   refactor に `Launcher` を足すのも機能の追加。nextcms は v0.4.0 に固定なので今回は影響しない。
2. flix.toml の version・`launch.Version` を 0.10.0 に（`make test-go` がそろいを見る）。README（英・日）の Installing・Usage・Layout に Go の要件と `go/launch` を書く。
3. release.yml に「`go/v<版>` の tag が同じ commit を指しているか」を見る 1 行を足す（打ち忘れると engine が pseudo-version に戻る）。checkout は発火した ref しか取らないので、
   `git ls-remote --tags origin "refs/tags/go/v$ver"` の答えを `$GITHUB_SHA` と比べる形にする（`make release` も同じ形）。
   `go/v*` は release.yml の `v*` に当たらないので 2 回走る事は無い。
4. CI（ubuntu・macos・windows）が緑の main の commit に tag を 2 つ: `v0.10.0`（release.yml が shim の jar を組んで GitHub の release に付ける）と
   **`go/v0.10.0`**。push は `git push --atomic origin v0.10.0 go/v0.10.0` で 1 回に（片方だけ届いて release が走る事故を防ぐ）。**push は人の了承の後**（この計画では書くだけ）。
5. release の `flixlint-shim-0.80.0.jar` の sha256 を取る（shim/*.scala は変えないが、組み直した jar の bytes が同じとは限らないので必ず取り直す）。
6. engine（人の了承の後に別の branch で）: `cd go && go get github.com/ababup1192/flixlint/go@v0.10.0`、hooks.json の `flixlintVersion`・`shimSha256` を上げ、
   §4 の変更と §4.1 の test を**同じ commit** で入れる。`make status` → 波及した所だけ `make test-<name>`・go test。
   `fge new` の産声（lint-flixlint）と `bin/fge refactor search` の resolved・typed の索引を、mac の bash 3.2 の環境で 1 回ずつ確かめる。

## 8. 段・見積もり・危険・しない事

### 8.1 段と見積もり（実時間）

| 段 | 中身 | 見積もり |
|---|---|---|
| 0 | 偽の java（TestMain で test 自身）を書き、v0.9.2 の bash（bash 5）を場面ごとに 1 回流して golden を取る。§6 の bash の起動の数もここで取る | 0.8 h |
| 1 | go/launch の土台（引数・usage・Home・flix-jar の移植・cache・hash・socket・classpath・Dir と Environ）と単体テスト | 2.5 h |
| 2 | 3 つの道（索引・lint と組み直し・check）・shim の組み直し・常駐（client・切り離した server・stop）・ctx と終了コード、golden を緑 | 2.5 h |
| 3 | cmd/flixlint・bin/flixlint の sh shim（flix-refactor・flix-search も一時ファイル → mv に）・make test / test-resolved / test-resident（JVM の待ち 20 分ほど込み） | 1.5 h |
| 4 | CI（setup-go と test-go・macOS の go test と bash 無しの 1 本・Windows の pwsh 直）・README・§6 の測り | 1 h |
| 5 | refactor の `Builder.Flixlint` を `Launcher` に置き換え（§2.1 の全部）と test・レビュー（最大 3 回）・release の準備（tag は了承の後） | 1.5 h |
| 6 | engine: go.mod・`FlixlintDir(r, version)` と版の照合・`fge-go flixlint` の口・LintFlixlint と useEngineFlixlint を子として・版の test・確かめと測り | 1.5 h |
| | 計 | **約 11 h**（flixlint 側 9.5 h・engine 側 1.5 h） |

第 1 版の 13 h から: 旧 bash の保存と shell の差分の台をやめた分（−1.5 h）、seed と flixjar のついでの直しを外した分（−0.5 h）を引き、
refactor の 3 か所（＋0.5 h）・hooks.json の表（＋0.5 h）・CI の Go（＋0.2 h）を足し、同じプロセスで流す道を無くした分（−0.2 h）を引いた。

### 8.2 危険

- **Windows の MSYS のパス変換**: Git Bash から shim → Go の exe を起こすと、MSYS が `/c/...` の形の引数と環境変数を `C:/...` に変える（native の exe へ渡す時）。
  bash の時は java へ渡る所で同じ事が起きていた。Go 側は変換済みの字を受ける前提で書き、CI の Git Bash と pwsh 直の 2 通りで押さえる。
- **常駐の server の寿命**: 切り離しを間違えると、launcher が抜けた時に server も落ちる（毎回冷えた起動になり、遅くなるが誤りにはならない）。
  `test-resident` の「2 回目は増分」と、ps で server が残っている事を見る節で押さえる。engine は常駐を使わない。
- **Go の toolchain**: 利用者の go が go.mod の `go 1.26.5` より古いと `GOTOOLCHAIN=auto` が toolchain を取りに行く（ネットワーク）。shim は `GOTOOLCHAIN` を触らず、README に版を書く。CI は setup-go で避ける。
- **出る順**: CLI と `fge-go flixlint` は fd をそのまま子へ渡すので変わらない。library を `*os.File` でない Writer で呼ぶと 2 つの間の順が変わりうる（今の呼び手には無い）。
- **hooks.json の形の切り替え**: ゲームに新しい fge-go と古い hooks.json が届く道があると、§4.1 の受け皿（`flixlintVersion == launch.Version` の時だけ古い欄を使う）か止まり方の 1 行で拾う。
- **golden の穴**: 偽の java で見られるのは launcher の持ち分だけ。Java 側の字は test/run.sh の期待の字が押さえる（両方で守る）。

### 8.3 しない事

- **Go で常駐の client を書く**（client の JVM を無くす）: 線の形（protocol 2）は README と `test/resident/*.hex` に固まっていて書けるが、今回は java の client のまま。
  engine は常駐を使わないので得が無く、`--timeout`・busy の字・`V` の扱いまで写す手間が要る。次の候補として残す。
- 規則の engine の .flix を `go:embed` で binary に入れる（engine の git clone を無くす）: module の外（`../src`）は embed できず写しが要る。
- `--timeout` を 1 回きりの JVM にも効かせる: 振る舞いが変わる。
- CLI の引数・出力・終了コードの変更（§3.3 の表の物を除く）。
- bin/flix-jar・test/*.sh・Makefile を Go にする（Go が要らない口として bash のまま残す）。
- `fgeinstall/seed.go`・`stageengine/seed.go` の確かめの直し（shim が残るので今のまま通る）と、`FindFlixJar` の bin/flix-jar を `go/internal/flixjar` へ寄せる件（engine は Host の bin/flix.jar で先に当たる）。どちらも次の release へ。
- engine の `engine/*.flix`、fge の他の道具、nextcms の版上げ。

## 9. 人に決めてほしい事（残り）

1. §3.3 の「意図して変える所」をこのまま入れてよいか。特に、java が無い時を 127 から 4 にする事と、stdin を null にする事。

## 10. レビュー 1 への答え

| 番号 | 扱い | どこ |
|---|---|---|
| M1 | 入れた。全 OS で `%d`。OS ごとの部品・§3.2 の段落・§8.2 の「鍵のずれ」を消し、§3.3 に「切り替えた直後に 1 回作り直す」 | §1.5・§3.2・§3.3 |
| M2 | 入れた。Go が触るファイルは Dir から解き、argv と die の字はそのまま。単体テストに「Dir ≠ cwd」 | §2・§5.4 |
| M3 | 入れた。`Environ []string` 1 つから読む・子へ渡す・PATH を引く | §2・§5.4 |
| M4 | 入れた。registry の前で拾う・`--list` に出さない・Home と java は頭の引数 `--home`・`--java` | §4 |
| M5 | 入れた。`Launcher{Cmd, Home}` と 3 か所・refactor の test | §2.1 |
| M6 | 入れた。lint-flixlint も refactor も `fge-go flixlint` を子として起こす。同じプロセスで流す道は無くした | §4 |
| M7 | 入れた。全 job に setup-go・test の job で make test-go・Windows は shim が `.exe` を付ける | §3.1・§5.7 |
| M8 | 入れた。版の正は `launch.Version`。hooks.json は shim の jar の名前と sha256 の版ごとの表だけ | §4.1 |
| S1 | 入れた。旧 bash と shell の差分の台をやめ、fakejava と 1 回だけ取る golden | §5.2・§5.3 |
| S2 | 入れた | §5.5 |
| S3 | 入れた（seed・flixjar は次へ） | §8.3 |
| S4 | 入れた | §2 |
| S5 | 入れた（4 にする。人の了承を §9 で聞く） | §1.8・§3.3 |
| S6 | 入れた（null） | §1.9・§2・§3.3 |
| S7 | 入れた（cmd/flixlint が送り直す） | §2・§3.3 |
| S8 | 入れた | §1.4・§3.3 |
| S9 | 入れた | §1.7・§2・§5.4 |
| S10 | 入れた | §3.3 |
| S11 | 入れた | §1.4・§3.3 |
| S12 | 入れた | §1.6・§2 |
| S13 | 入れた | §2（cache.go） |
| S14 | 入れた（flix-refactor・flix-search も） | §3.1 |
| S15 | 入れた | §0 |
| S16 | 入れた（呼び方ごとの表） | §6.2 |
| S17 | 入れた | §6.3 |
| S18 | 入れた（go/v の照合の 1 行・Version の test を CI で） | §7.3・§5.4 |
| S19 | 足す物無し（v0.10.0 のまま） | §7.1 |

### 10.2 レビュー 2 への答え

| 番号 | 扱い | どこ |
|---|---|---|
| M1 | 入れた。hooks.json の形は今のまま。版の正だけ `launch.Version`、clone の tag と置き場は `FlixlintDir(r, version)`。shims の表と受け皿は作らない | §4.1 |
| M2 | 入れた。`Builder.Flixlint` を `Launcher` に置き換え、二股は作らない。漏れていた所を表に | §2.1 |
| M3 | (a) を採った。Windows は Git Bash があれば今と同じ。flix.jar を Go で引く口は次の候補 | §0 |
| M4 | 入れた。`git ls-remote` と `$GITHUB_SHA`、`git push --atomic`（書くだけ） | §7 |
| S1・S2 | 入れた（直後だけ読む・`--home` 必須） | §4 |
| S3 | 入れた（TestMain で test 自身） | §5.2 |
| S4・S5 | 入れた（lint-flixlint の壁時計・fge-go --version を中央値で） | §6 |
| S6 | 入れた（送り直しは Unix だけの build tag のファイル） | §4 |
| S7 | M1 で正しいまま | §8.3 |
| S8 | 入れた（FLIXLINT_SHIM の Setenv を消す） | §4 |
