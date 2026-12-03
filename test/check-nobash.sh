#!/bin/sh
# bash の無い PATH で、組んだ Go の flixlint が fixture を resolved で lint して同じ報告を出す事（bin/flixlint の sh も通らない）。
#
#   test/check-nobash.sh FLIX_JAR SHIM_JAR
#
# WhyNot: test/run.sh は流さない。bash の配列と mktemp に頼り、ここで見たいのは「bash 無しで動く」事だけ。
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
flix_jar="$1"; shim="$2"
(cd "$here/go" && go build -o "$here/build/go/flixlint" ./cmd/flixlint)
# PATH には java と go の入った 1 本の bin だけを置く（/bin・/usr/bin は入れないので bash も sh も引けない）。
bin="$here/build/nobash-path"
rm -rf "$bin"; mkdir -p "$bin"
ln -s "$(command -v java)" "$bin/java"
if PATH="$bin" command -v bash >/dev/null 2>&1; then echo "bash is still on PATH" >&2; exit 1; fi
out="$here/build/nobash.txt"
set +e
(cd "$here/test/fixture" && env -i PATH="$bin" HOME="${HOME:-/tmp}" FLIXLINT_HOME="$here" "$here/build/go/flixlint" \
  --flix-jar "$flix_jar" --shim "$shim" --rules rules/rules.flix --today 2026-09-19 --stage resolved \
  --build-dir "$here/build/nobash" src) > "$out"
code=$?
set -e
[ "$code" = 1 ] || { echo "expected exit 1, got $code" >&2; cat "$out" >&2; exit 1; }
diff "$here/test/expected.txt" "$out"
echo "nobash: ok"
