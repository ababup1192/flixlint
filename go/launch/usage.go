package launch

// usage は -h・--help と、知らない旗の後に出す字（v0.9.2 の bin/flixlint の頭のコメントと同じ字）。
const usage = `flixlint: architecture rules for Flix, checked on the compiler's AST.

  flixlint [--flix-jar JAR] --rules PATH/rules.flix [--pkg FPKG]... [--jar JAR]... [--stage typed|resolved]
           [--today YYYY-MM-DD] [--limits FILE.json|DIR [--limits-base FILE.json|DIR] [--held]] [--facts-out DIR] [--build-dir DIR] [--project-root DIR] [--offline] [--shim JAR]
           [--java-opts "..."] [--spans FILE] [--resident [--heap-mb N] [--idle-minutes N] [--run-limit SECONDS]] [--timeout SECONDS] SRC...
  flixlint --resident-stop [--flix-jar JAR] [--shim JAR]
  flixlint --check [--version-file FILE] [--flix-jar JAR] [--shim JAR] [--heap-mb N] [--idle-minutes N] [--run-limit SECONDS] [--timeout SECONDS]
  flixlint [--flix-jar JAR] --spans FILE [--stage typed|resolved] [--pkg FPKG]... [--jar JAR]... [--project-root DIR] [--offline] SRC...
  flixlint --socket-name ROOT IDENTITY
  flixlint --version

--spans FILE also writes the position of every name (README "Spans"); without --rules only that index is written.
--limits: a ratchet at its limit holds its violations; one line on stderr counts them and <build-dir>/held.txt has them
all (--held lists them on stdout too).

`
