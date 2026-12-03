# go-launcher.md レビュー 2（第 2 版）

点数: **83 / 100**（第 1 版は 72）

レビュー 1 の M1〜M8 は、どれも方向が正しく直っている。特に次の 4 つは良い。

- wc の字を全 OS で `%d` にし、OS ごとに合わせる部品を消した。
- `Options` を `Environ` 1 つにまとめ、相対パスは `Dir` から解く決まりを書いた。
- fge-go の main が registry を引く前に `flixlint` を拾う。
- lint も索引も `fge-go flixlint` を子として起こす形に 1 本化した。

S1〜S19 もすべて反映されている。

残った減点は、直した所が engine と refactor の**読み手を全部は数えていない**ことから来ている。

- hooks.json の形を変えると、`flixlintVersion` を読む所が計画の挙げた 2 か所の外に 4 つある。
- `Launcher{Cmd, Home}` の表から、`b.Flixlint` を頭に使う別のコマンドと、Home を読む所が漏れている。
- Windows で bash を要らなくする目標は、lint-flixlint と索引のどちらでもまだ届いていない。
- release の照合の 1 行は、そのままだと CI で必ず落ちる。

---

## レビュー 1 の M の確かめ

| 番号 | 判定 | ひとこと |
|---|---|---|
| M1 | 直った | `%d`・§3.3 に作り直しの 1 行。golden の key を `<KEY>` に置き換えて取るのも正しい |
| M2 | 直った | Dir から解く決まりと「Dir ≠ cwd」のテスト。shim を組む時の `--jar` だけを例外にしたのも筋が通る |
| M3 | 直った | `Environ []string`。PATH を引くのもここから |
| M4 | 直った | registry の前で拾う・`--list` に出さない・`--home`・`--java` を頭の引数で渡す。新しい穴は下の S1 |
| M5 | **半分** | 表に載った 4 か所の直し方は正しい。ただし漏れがある → 新 M2 |
| M6 | 直った | lint も refactor も子として起こす。Job・シグナル・終了コードは今の部品が持つ |
| M7 | 直った | setup-go・test-go・`.exe` |
| M8 | **向きは正しいが、読み手の数え漏れ** → 新 M1 |

---

## 必須（M）

### M1. hooks.json から `flixlintVersion` を外すと、計画が挙げていない 4 か所が壊れる。形は変えない方が軽い

計画の §4.1 が直すのは `prepareFlixlint` と `flixlintpin.ShimJar` だけ。engine の中で `flixlintVersion`・`shimJar`・`shimSha256` を読んでいる所は、ほかにもある。

- `go/internal/hooks/pkg.go` の `FlixlintDir(r)`。版が無いと `""` を返す。cmd_flixlint.go 54・flixlintpin/pin.go 26・fgeinstall/seed.go 50 がこれを使う。
- `go/internal/hooks/rules.go`。
  - 191 行の検査は `fl.FlixlintVersion != nil` の時しか欄を見ないので、新しい形の `shims` の表は**何も検査されない**。
  - 159 行には**既に 1 つ前の古い形（Legacy.Server）からの受け皿**がある。計画の受け皿を足すと、受け皿が 2 つ・形が 3 つになる。
- `go/internal/fgeinstall/seed.go` 50–80 と `go/internal/stageengine/seed.go` 40–46。配る engine に flixlint の cache を同梱し、配った先へ置く道で、どちらも `*sv.FlixlintVersion` と `*sv.ShimSHA256` を参照する。§8.3 は「seed は次の release へ（今のまま通る）」としているが、hooks.json から欄が消えれば**今のままでは通らない**。stageengine は「flixlintVersion・shimJar・shimSha256 が要る」で止まる。
- 逆向きの食い違いもある。古い fge-go（0.9.x の bash の道）に新しい形の hooks.json が届くと、`FlixlintVersion == nil` で flixlint 節が無い扱いになり、lint-flixlint は「flixlintVersion と repoUrl が要る」で止まる。計画の受け皿は新しい fge-go の側にしか無い。

おすすめは、**hooks.json の形は今のまま（`flixlintVersion`・`shimJar`・`shimSha256`）にし、版の正だけを `launch.Version` にする**こと。

- engine は clone する tag も cache の置き場も `launch.Version` から決める。`hooks.FlixlintDir(r)` は `FlixlintDir(r, version)` に替える。
- hooks.json の `flixlintVersion` は「`launch.Version` と同じか」を見るだけに使う。違えば §4.1 の 1 行の直し方で止まる。
- engine の go test は「`flixlintVersion == launch.Version`」を見る。

こうすれば seed・stageengine・rules.go の検査・Legacy の受け皿はどれも触らずに済み、古い形と新しい形を両方読む受け皿も要らない。§9 の 2 も答えが不要になる。版ごとの `shims` の表で得られるのは「1 つの hooks.json で複数の版を持てる」ことだけだが、fge-go と hooks.json は同じ手順で一緒に届く（§4.1 の前提）ので、この得は使わない。**見積もりは −0.5 h**。

表の形をどうしても採るなら、上の 4 か所と、rules.go の `shims` の検査を §4・§8.1 の段 6 に足し、§8.3 から seed を外す（今回直す側へ移す）。

### M2. `Launcher{Cmd, Home}` の表に、`b.Flixlint` を使う所の漏れがある。二股をやめて 1 つの形にする

§2.1 の表は 4 か所だが、`go/refactor` の中で `b.Flixlint`（または FindFlixlint の答え）を頭やパスとして使う所は、ほかにもある。

| 所 | 今 | Launcher の時に起きる事 |
|---|---|---|
| `run.go` 801 の `FindFlixlint(root, a.flixlint, cfg)` | 見つからなければ「flixlint が見つかりません」で exit 2 | engine のゲーム（submodule 無し・PATH に無し）では、Launcher を渡しても**ここで先に止まる**。第 1 版にあった「在れば FindFlixlint を飛ばす」が第 2 版の表から消えている |
| `unuseduse.go` 93 の `cmd := []string{b.Flixlint}` | `--rules` の lint を流す 2 本目のコマンド | 頭が `Launcher.Cmd` にならず、空のパスか古い bash を起こす |
| `rewrite.go` 847 → `generic.go` 264 の `loadAstNames(b.Flixlint)` | EvalSymlinks の親の親の `shim/AstNames.scala` を読む | fge-go の 2 つ上を読んで「AstNames.scala が読めない」で止まる |
| `index.go` 277 の字 | `b.Flixlint` のパスを出す | fge-go のパスを flixlint として出す |
| `run.go` 806 の `ChooseFlixJar(root, fl, …)` → `FindFlixJar` | flixlint の隣の flix-jar | 表の 3 行目と同じ扱いが要る |
| `run.go` 808 の `a.flixlint != "" \|\| os.Getenv("FGE_FLIXLINT") != ""` | engine は今 FGE_FLIXLINT を Setenv するので、ここで `shared.ShimJar = ""` になっている | Setenv をやめると Shared の shim（hooks.json の版）が使われるようになる。害は無いが、振る舞いが変わることを書く |

「Cmd が空なら従来どおり Flixlint」という二股を残すと、こうした漏れが今後も出る。そこで **`Builder.Flixlint string` を `Builder.Launcher` に置き換える**。

- `FindFlixlint` は `Launcher{Cmd: [path], Home: <path の親の親>}` を返す。
- `Options.Launcher` が在れば、`FindFlixlint` を呼ばずにそれを使う。
- `shimFiles`・`loadAstNames`・`version`・`indexError` は全部 `Launcher.Home`／`Launcher.Cmd` から読む。

`b.Flixlint` という欄が無くなるので、漏れはコンパイラが拾う。テストに「Launcher の時、unused-use と rewrite（AstNames）も Launcher.Cmd・Home を使う」「FindFlixlint を呼ばない」を足す。段 5 は +0.5 h 見込む（M1 の −0.5 h と相殺）。

### M3. Windows で bash が要らなくなるのは、まだ `fge-go flixlint` の中だけ

§0 の理由 3（Git Bash が無いと動かない）について、engine 側の 2 つの道は今もほかの所で bash を起こしている。

- **lint-flixlint**: `l.flixJar()` が `shellrun.Command(l.script("flix"))` で `bin/flix` を `FLIX_PRINT_JAR=1` で流す（launcher/flixlint.go 82–97。`FLIXLINT_JAR` を渡した時だけ通らない）。
- **refactor の索引**: `sharedServer` → `flixlintpin.FlixJar` が同じく `shellrun.Command(bin/flix)`（pin.go 74–85）。

なので Git Bash の無い Windows では、どちらも flixlint を起こす前に止まる。どちらかを選んで計画に書く。

- (a) §0 と §7.6 の確かめを「bash 3.2 の mac で動く・Windows は Git Bash があれば今と同じ」に狭め、Windows で bash を外すのは次の段と明記する。
- (b) flix.jar の場所を Go で引く口（bin/flix が FLIX_PRINT_JAR で答えている決め方の移植）を engine に足し、段 6 に入れる。

(a) なら追加の時間は 0。(b) は engine の拡張の相談に当たる。

### M4. release.yml の「`go/v<版>` が同じ commit か」の 1 行は、そのままでは落ちる

`actions/checkout` は既定で、発火した ref だけを浅く取る（release.yml に `fetch-depth`・`fetch-tags` の指定は無い）。v0.10.0 の push で走った job からは `go/v0.10.0` が見えず、`git rev-parse go/v0.10.0` は必ず失敗する。workflow_dispatch の道は job の中で `v<版>` を作るので、go の tag は先に push してあることが前提になる。

→ 照合は `git ls-remote --tags origin "refs/tags/go/v$ver"` の答えを `$GITHUB_SHA` と比べる形にする（checkout の設定に依らない）。tag は `git push --atomic origin v0.10.0 go/v0.10.0` で 1 回に push する（片方だけ届いて release が走る事故を防ぐ）。§7.3・§7.4 にこの 2 つを書く。

---

## 提案（S）

- **S1.** fge-go が頭の `--home`・`--java` を読むのは、**`flixlint` の直後に続く間だけ**、と書く。後ろの flixlint の引数（SRC の名前など）に同じ字が出ても食べないため。値の無い `--home` は 4 で止める。
- **S2.** `--home` が無い時に fge-go が自分で `prepareFlixlint` を流すと、git clone と shim の http の取得が走る。手で叩く時のための口なら、stderr に「hooks.json の版を取りに行きます」と 1 行出す。要らなければ口ごと無くし、`--home` を必須にする方が軽い（呼ぶのは fge-go 自身だけ）。
- **S3.** 偽の java は `internal/fakejava` を test の中で `go build` するより、**test の実行ファイル自身を `Options.Java` に指し、`TestMain` で環境変数を見て偽の java として振る舞う**形の方が軽い。test の中の go build（数秒・Windows の `.exe`）も、余分な main の package も要らない。scala-cli・devbox は、同じ実行ファイルを一時ディレクトリへその名前で写せば済む。
- **S4.** 起動の時間の測り方に、**lint-flixlint 全体の壁時計**を足す。engine の道は `fge-go flixlint` の 1 本だけでなく、`fge-go flixlint-prepare`（fge-go を 1 本起こす・shim の jar の sha256 を毎回計算する・pin.go 27）と `bin/flix`（bash）も起こす。§6.2 の「25 ms 以下」は子 1 本の数で、利用者が待つ時間ではない。偽の java の下で lint-flixlint 全体を前後で比べる行を 1 つ足し、prepare を同じプロセスへ寄せるかどうかは数を見てから決める（今回はしない、でよい）。
- **S5.** 目標の数は届く見込み。この Mac でざっくり測ると、絞った find（`go/cmd go/go.mod`）は 1 回約 8 ms、`sh -c :` は 3〜10 ms（揺れが大きい）で、shim 経由 35 ms 以下は届く。`fge-go --version` の 18 ms は zsh のループで測った荒い数なので、§6.3 の中央値で取り直す時に下限として並べる、と書いておく。
- **S6.** §2 の「ctx と signal の送り直しの 10 行を cmd/flixlint と fge-go に写す」は、写す先が 2 つだけなら写すのでよい。ただし Unix と Windows で分かれる（送り直しは Unix だけ）ので、写す 10 行は build tag の付いた 2 ファイルになる。段 6 の見積もりに含めておく。
- **S7.** §8.3 の「seed の直しは次の release へ」は、M1 のおすすめを採れば正しいままになる。表の形を採るなら矛盾するので消す。
- **S8.** run.go 808 の `FGE_FLIXLINT` の判定は、Setenv をやめると engine の索引で Shared の shim を使うようになる（M2 の表）。`useEngineFlixlint` の `FLIXLINT_SHIM` の Setenv も同じく要らなくなるはずなので、残すか消すかを §4 に書く。

## 見積もり

11.5 h から動くのは次のとおり。M1 のおすすめ（hooks.json の形を変えない）で −0.5 h。S3（test の中の go build をやめる）で −0.2 h。M2（Launcher の置き換えと漏れた 3 か所）で +0.5 h。M3 を (a) で書くなら ±0。差し引き**約 11 h**。

これ以上は削らない方がよい。golden（1 h）・Windows の pwsh 直・macOS の bash 無しの 1 本は、今回の目的（bash 3.2・Windows）をそのまま確かめる物だから。

---

## 見たもの

- 第 2 版の全文（§0〜§10。§10 の表と本文を、M・S ごとに突き合わせた）。
- flixlint の go: `refactor/run.go`（801 FindFlixlint・806 ChooseFlixJar・808 FGE_FLIXLINT・826 Builder）、`refactor/unuseduse.go`（93 の cmd の頭）、`refactor/generic.go`（264 loadAstNames）、`refactor/rewrite.go` 847、`refactor/index.go`（277・292・452・643・766）、`refactor/flixjar.go`（ChooseFlixJar）。
- `.github/workflows/release.yml`（checkout に fetch-depth・fetch-tags の指定が無い）。
- engine: `go/internal/hooks/rules.go`（27–29 の欄・159 の Legacy の受け皿・191 の検査）、`go/internal/hooks/pkg.go`（FlixlintDir）、`go/internal/fgeinstall/seed.go`、`go/internal/stageengine/seed.go`、`go/internal/flixlintpin/pin.go`（ShimJar・FlixJar の bin/flix）、`go/internal/launcher/flixlint.go`（flixJar の bin/flix）、`go/cmd_flixlint.go`、`go/cmd_refactor.go`。
- 実測: 絞った find と `sh -c :`（それぞれ 20 回・荒い数）。
- java・flix・claude -p は起こしていない。go build / go test も流していない。commit・push はしていない。
- engine の .flix の名前は引いていない（Go・JSON・YAML だけで足りた）。refactor は 0 回、.flix への grep も 0 回。

残したプロセス 0
