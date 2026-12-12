#!/usr/bin/env bash
# Usage: scripts/rename.sh <go-module> <name>, e.g. scripts/rename.sh github.com/mattis-infra/billing billing
set -euo pipefail

old_module='github\.com/ingvarmattis/example'
template_workflow=ingvarmattis/go-microservice-template/.github/workflows/go-service.yml@main

module=${1:?usage: $0 <go-module> <name>}
name=${2:?usage: $0 <go-module> <name>}

if [[ ! $name =~ ^[a-z][a-z0-9]*$ ]]; then
  echo "name must be lowercase letters and digits (it becomes a Go package, proto package and env prefix)" >&2
  exit 1
fi

cd "$(dirname "$0")/.."

if [ ! -d gen/servergrpc/example ]; then
  echo "already renamed" >&2
  exit 1
fi

title="$(tr '[:lower:]' '[:upper:]' <<<"${name:0:1}")${name:1}"
upper=$(tr '[:lower:]' '[:upper:]' <<<"$name")

rm -rf gen/servergrpc/example gen/docs .github/workflows/go-service.yml

# -i.bak is the only in-place form both BSD and GNU sed accept.
git ls-files | grep -v -e '^LICENSE$' -e '^go.sum$' -e '^scripts/' -e '^gen/servergrpc/example/' -e '^gen/docs/' \
  -e '^.github/workflows/go-service.yml$' | while read -r f; do
  [ -f "$f" ] || continue
  sed -i.bak \
    -e "s#${old_module}#${module}#g" \
    -e "s#\./\.github/workflows/go-service\.yml#${template_workflow}#g" \
    -e "s#example#${name}#g" \
    -e "s#Example#${title}#g" \
    -e "s#EXAMPLE#${upper}#g" \
    "$f"
  rm -- "$f.bak"
done

git ls-files | grep example | sort -r | while read -r path; do
  [ -e "$path" ] || continue
  target=${path//example/$name}
  mkdir -p "$(dirname "$target")"
  git mv -f "$path" "$target"
done
find . -depth -type d -name '*example*' -not -path './.git/*' -empty -delete

sed -i.bak '/^      deploy: false$/d' .github/workflows/ci.yml
rm -- .github/workflows/ci.yml.bak

buf generate
go mod tidy
go build ./...

sed -i.bak -e 's/ rename / /' -e '/^rename:/,/^$/d' makefile
rm -- makefile.bak
rm -r scripts

echo "Renamed to $module ($name)."
