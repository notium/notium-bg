#!/usr/bin/env bash
# Compile les bibliothèques C de Notium BG (libopus, whisper.cpp) depuis les
# copies sous l'organisation notium, aux commits de tool/deps/deps.lock, et
# les installe dans third_party/install (ignoré par git).
#
# Usage, à la racine du dépôt :
#
#   tool/deps/build.sh               # processeur seul, optimisé pour ce poste
#   GPU=vulkan tool/deps/build.sh    # avec la carte graphique par Vulkan
#   NATIVE=0 tool/deps/build.sh      # binaire portable (CI)
#   source tool/deps/env.sh          # variables pour go build et go test
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
deps=${NOTIUM_DEPS:-$root/third_party}
prefix=$deps/install
gpu=${GPU:-}
native=${NATIVE:-1}
jobs=$(nproc 2>/dev/null || echo 4)

checkout() { # nom dépôt commit
  local dir=$deps/src/$1
  if [ "$(git -C "$dir" rev-parse HEAD 2>/dev/null)" = "$3" ]; then
    return
  fi
  rm -rf "$dir"
  mkdir -p "$dir"
  git -C "$dir" init -q
  git -C "$dir" remote add origin "$2"
  git -C "$dir" fetch -q --depth 1 origin "$3"
  git -C "$dir" checkout -q --detach FETCH_HEAD
  [ "$(git -C "$dir" rev-parse HEAD)" = "$3" ] || { echo "commit inattendu pour $1" >&2; exit 1; }
}

while IFS=$'\t' read -r name repo commit _version _license; do
  case $name in ''|'#'*) continue ;; esac
  echo "== $name $commit"
  checkout "$name" "$repo" "$commit"
done < "$root/tool/deps/deps.lock"

native_flag=OFF
[ "$native" = 1 ] && native_flag=ON

cmake -S "$deps/src/opus" -B "$deps/build/opus" -DCMAKE_BUILD_TYPE=Release \
  -DOPUS_BUILD_SHARED_LIBRARY=OFF -DOPUS_BUILD_TESTING=OFF -DOPUS_BUILD_PROGRAMS=OFF \
  -DCMAKE_POSITION_INDEPENDENT_CODE=ON -DCMAKE_INSTALL_PREFIX="$prefix" > "$deps/opus-cmake.log"
cmake --build "$deps/build/opus" -j "$jobs" > "$deps/opus-build.log"
cmake --install "$deps/build/opus" > /dev/null

whisper_opts=(-DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF
  -DWHISPER_BUILD_EXAMPLES=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF
  "-DGGML_NATIVE=$native_flag" -DCMAKE_INSTALL_PREFIX="$prefix")
case $gpu in
  # OFF explicite : un build/ déjà configuré avec Vulkan garderait sinon
  # l'option en cache.
  '') whisper_opts+=(-DGGML_VULKAN=OFF) ;;
  vulkan) whisper_opts+=(-DGGML_VULKAN=ON) ;;
  *) echo "GPU=$gpu inconnu (vide ou vulkan)" >&2; exit 1 ;;
esac
cmake -S "$deps/src/whisper.cpp" -B "$deps/build/whisper.cpp" "${whisper_opts[@]}" > "$deps/whisper-cmake.log"
cmake --build "$deps/build/whisper.cpp" -j "$jobs" > "$deps/whisper-build.log"
cmake --install "$deps/build/whisper.cpp" > /dev/null

# Une seule archive pour whisper.cpp et ggml : l'ordre de liaison des
# archives statiques ne compte plus.
libs=(libwhisper.a libggml.a libggml-cpu.a libggml-base.a)
[ "$gpu" = vulkan ] && libs+=(libggml-vulkan.a)
(
  cd "$prefix/lib"
  rm -f libnotium_whisper.a
  { echo "CREATE libnotium_whisper.a"; for l in "${libs[@]}"; do echo "ADDLIB $l"; done; echo SAVE; echo END; } | ar -M
)
echo "$gpu" > "$prefix/gpu"
echo "Bibliothèques installées dans $prefix. Ensuite : source tool/deps/env.sh"
