# ci-speed 引き継ぎ

## 段 1 調べ
- windows・macos が test から受け取る物は shim の jar（artifact `shim`）だけ。
- make test（typed）と make test-resolved は build/ の作業場を互いに要らない（同じ名前の dir を使うだけで、別 job なら別の場所）。要る物は flix.jar と shim。

## 段 2 直し
- 新: .github/actions/build-shim（JDK・scala-cli・flix.jar・shim を組む）。
- job: shim（組んで artifact）/ test / test-resolved（各自で shim を組む）/ windows・macos（needs: shim）。
- make test-go は短い方の test-resolved へ。

## 段 3
- CI の実時間は push しないと分からない。
