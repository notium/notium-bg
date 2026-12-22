#!/usr/bin/env bash
# Construit notium-bg.exe pour Windows 10 et 11 (64 bits), depuis Linux, dans
# dist/windows, avec le Git à embarquer (dist/windows/git). L'installateur se fabrique ensuite sous Windows avec Inno
# Setup : voir packaging/windows/notium-bg.iss et .github/workflows/windows.yml.
#
# Paquets : g++-mingw-w64-x86-64-posix cmake gcc g++ glslc spirv-headers
# libvulkan-dev curl unzip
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
# Git pour Windows, édition MinGit, telle que publiée par le projet (version
# stable du 30/11/2026). Pour en changer : version stable d'au moins 10 jours,
# puis tool/sbom/extra_resources.csv et licenses/.
git_version=2.56.1.2
git_sha256=e9a9cad9be796c049d2bf709aadb728d85615011675b8e0c67548bda66f30d28
curl -fsSL --retry 3 -o "$sortie/mingit.zip" \
  "https://github.com/git-for-windows/git/releases/download/v2.56.1.windows.2/MinGit-$git_version-64-bit.zip"
echo "$git_sha256  $sortie/mingit.zip" | sha256sum --check --quiet
unzip -q "$sortie/mingit.zip" -d "$sortie/git"
rm "$sortie/mingit.zip"
# Sans Git Credential Manager : il ne sert qu'aux adresses HTTPS avec mot de
# passe, pèse 55 Mo et contient une bibliothèque de Microsoft non libre.
rm -r "$sortie"/git/{mingw64,ucrt64/doc/git-credential-manager} \
  "$sortie"/git/ucrt64/bin/{git-credential-manager.exe,msalruntime.dll,av_libglesv2.dll,libSkiaSharp.dll,libHarfBuzzSharp.dll}
echo "Construit dans $sortie."
