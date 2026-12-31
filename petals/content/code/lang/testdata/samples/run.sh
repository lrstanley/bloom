#!/bin/bash
set -euo pipefail # strict
name="${1:-world} $HOME $(date +%s)"
echo 'it is $raw' "a \" b" ${#name} $? $#
cat <<EOF > out.txt
hello $name
EOF
cat <<-'END'
	raw
	END
for f in *.txt; do [[ -f "$f" ]] && echo "$f"; done
function greet() { local x=$((1 + 2)); return 0; }
url=http://x.y/#anchor
git commit -m "multi
line" && exit 1
