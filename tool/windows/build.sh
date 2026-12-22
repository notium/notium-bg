#!/usr/bin/env bash
# Construit notium-bg.exe pour Windows 10 et 11 (64 bits), depuis Linux, dans
# dist/windows. L'installateur se fabrique ensuite sous Windows avec Inno
# Setup : voir packaging/windows/notium-bg.iss et .github/workflows/windows.yml.
#
# Paquets : g++-mingw-w64-x86-64-posix cmake gcc g++ glslc spirv-headers
# libvulkan-dev
#
# Usage, à la racine du dépôt :
#
#   CIBLE=windows tool/deps/build.sh       # une fois, environ cinq minutes
#   tool/windows/build.sh [--tests] VERSION
#
# --tests construit aussi chaque suite de tests, à lancer sous Windows par
# tool/windows/tests.ps1.
set -euo pipefail

racine=$(cd "$(dirname "$0")/../.." && pwd)
cd "$racine"
tests=0
if [ "${1:-}" = --tests ]; then tests=1; shift; fi
[ $# = 1 ] || { echo "usage : build.sh [--tests] VERSION" >&2; exit 2; }
version=$1
bibliotheques=${NOTIUM_DEPS:-$racine/third_party}/windows/install
[ -f "$bibliotheques/lib/libnotium_whisper.a" ] ||
  { echo "Bibliothèques C absentes : lancer CIBLE=windows tool/deps/build.sh" >&2; exit 1; }

export GOOS=windows GOARCH=amd64 CGO_ENABLED=1 GOFLAGS=-tags=vulkan
export CC=x86_64-w64-mingw32-gcc-posix CXX=x86_64-w64-mingw32-g++-posix
export CGO_CFLAGS="-O2 -I$bibliotheques/include" CGO_LDFLAGS="-L$bibliotheques/lib"
# Tout est lié statiquement : notium-bg.exe ne demande aucune DLL en plus de
# celles de Windows.
statique=-extldflags=-static

sortie=dist/windows
rm -rf "$sortie"
mkdir -p "$sortie"

# Version en quatre nombres : 0.5.0-essai devient 0,5,0,0.
IFS=. read -r majeur mineur correctif _ <<< "${version%%[-+]*}.0.0.0"
ressources=cmd/notium-bg/ressources_windows_amd64.syso
trap 'rm -f "$ressources"' EXIT
x86_64-w64-mingw32-windres -I packaging/windows -O coff \
  -D "VERSION_NUM=$majeur,$mineur,$correctif,0" -D "VERSION=\\\"$version\\\"" \
  packaging/windows/notium-bg.rc "$ressources"

go build -trimpath -ldflags "-H windowsgui -X main.version=$version $statique" \
  -o "$sortie/notium-bg.exe" ./cmd/notium-bg

if [ "$tests" = 1 ]; then
  # Un dossier par paquet, sous le même chemin que ses sources.
  go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}' ./cmd/... ./internal/... |
    while read -r dossier; do
      [ -n "$dossier" ] || continue
      paquet=${dossier#"$racine"/}
      go test -c -ldflags "$statique" -o "$sortie/tests/$paquet/essai.exe" "./$paquet"
    done
fi
echo "Construit dans $sortie."
