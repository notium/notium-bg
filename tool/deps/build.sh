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
#   CIBLE=windows tool/deps/build.sh # pour Windows, compilé depuis Linux avec
#                                    # mingw-w64, dans third_party/windows
#   source tool/deps/env.sh          # variables pour go build et go test
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
deps=${NOTIUM_DEPS:-$root/third_party}
cible=${CIBLE:-}
gpu=${GPU:-}
native=${NATIVE:-1}
ar="ar"
cible_opts=()
case $cible in
  '') prefix=$deps/install build=$deps/build ;;
  windows)
    # Toujours portable et avec la carte graphique : un seul notium-bg.exe
    # sert à tous les postes (whisper_vulkan_windows.go se passe de la carte
    # graphique si le poste n'a pas de pilote Vulkan).
    prefix=$deps/windows/install build=$deps/windows/build
    gpu=vulkan native=0 ar=x86_64-w64-mingw32-ar
    # Les en-têtes de Vulkan ne dépendent pas du système : ceux de Linux
    # servent, isolés dans leur propre dossier pour ne pas mêler le reste de
    # /usr/include à la compilation pour Windows.
    entetes=$deps/windows/entetes
    rm -rf "$entetes"
    mkdir -p "$entetes" "$build"
    for d in vulkan vk_video spirv; do
      [ -d "/usr/include/$d" ] || { echo "/usr/include/$d manque (libvulkan-dev, spirv-headers)" >&2; exit 1; }
      ln -s "/usr/include/$d" "$entetes/$d"
    done
    cat > "$build/hote.cmake" <<'CMAKE'
set(CMAKE_C_COMPILER gcc)
set(CMAKE_CXX_COMPILER g++)
CMAKE
    cat > "$build/windows.cmake" <<'CMAKE'
set(CMAKE_SYSTEM_NAME Windows)
set(CMAKE_SYSTEM_PROCESSOR x86_64)
# « posix » : fils d'exécution de C++11, dont whisper.cpp a besoin.
set(CMAKE_C_COMPILER x86_64-w64-mingw32-gcc-posix)
set(CMAKE_CXX_COMPILER x86_64-w64-mingw32-g++-posix)
set(CMAKE_FIND_ROOT_PATH_MODE_PROGRAM NEVER)
CMAKE
    cible_opts=("-DCMAKE_TOOLCHAIN_FILE=$build/windows.cmake")
    ;;
  *) echo "CIBLE=$cible inconnue (vide ou windows)" >&2; exit 1 ;;
esac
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

cmake -S "$deps/src/opus" -B "$build/opus" "${cible_opts[@]}" -DCMAKE_BUILD_TYPE=Release \
  -DOPUS_BUILD_SHARED_LIBRARY=OFF -DOPUS_BUILD_TESTING=OFF -DOPUS_BUILD_PROGRAMS=OFF \
  -DCMAKE_POSITION_INDEPENDENT_CODE=ON -DCMAKE_INSTALL_PREFIX="$prefix" > "$deps/opus-cmake.log"
cmake --build "$build/opus" -j "$jobs" > "$deps/opus-build.log"
cmake --install "$build/opus" > /dev/null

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
[ "$cible" = windows ] && whisper_opts+=("${cible_opts[@]}"
  "-DVulkan_INCLUDE_DIR=$entetes" "-DGGML_VULKAN_SPIRV_INCLUDE_DIR=$entetes" -DVulkan_LIBRARY=vulkan-1
  -DVulkan_GLSLC_EXECUTABLE="$(command -v glslc)"
  "-DGGML_VULKAN_SHADERS_GEN_TOOLCHAIN=$build/hote.cmake"
  # En compilation croisée, ggml coupe d'office les instructions vectorielles,
  # et la transcription devient plusieurs fois plus lente. L'installateur
  # vérifie AVX2 (notium-bg.iss).
  -DGGML_SSE42=ON -DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_BMI2=ON -DGGML_FMA=ON -DGGML_F16C=ON
  # Sous Windows, GCC n'aligne pas la pile sur 32 octets : sans l'option de
  # l'assembleur, ces instructions feraient planter le programme.
  "-DCMAKE_C_FLAGS=-include $root/tool/deps/mingw.h -Wa,-muse-unaligned-vector-move"
  "-DCMAKE_CXX_FLAGS=-Wa,-muse-unaligned-vector-move")
cmake -S "$deps/src/whisper.cpp" -B "$build/whisper.cpp" "${whisper_opts[@]}" > "$deps/whisper-cmake.log"
cmake --build "$build/whisper.cpp" -j "$jobs" > "$deps/whisper-build.log"
cmake --install "$build/whisper.cpp" > /dev/null

# Une seule archive pour whisper.cpp et ggml : l'ordre de liaison des
# archives statiques ne compte plus.
# (Sous Windows, ggml nomme certaines des siennes sans « lib ».)
if [ "$cible" = windows ]; then
  for l in ggml ggml-cpu ggml-base ggml-vulkan; do
    if [ -f "$prefix/lib/$l.a" ]; then mv "$prefix/lib/$l.a" "$prefix/lib/lib$l.a"; fi
  done
fi
libs=(libwhisper.a libggml.a libggml-cpu.a libggml-base.a)
[ "$gpu" = vulkan ] && libs+=(libggml-vulkan.a)
(
  cd "$prefix/lib"
  rm -f libnotium_whisper.a
  { echo "CREATE libnotium_whisper.a"; for l in "${libs[@]}"; do echo "ADDLIB $l"; done; echo SAVE; echo END; } | "$ar" -M
)
echo "$gpu" > "$prefix/gpu"
if [ "$cible" = windows ]; then
  echo "Bibliothèques installées dans $prefix. Ensuite : tool/windows/build.sh"
else
  echo "Bibliothèques installées dans $prefix. Ensuite : source tool/deps/env.sh"
fi
