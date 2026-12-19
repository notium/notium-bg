# À sourcer après tool/deps/build.sh : variables pour go build, go test et
# go vet.
#
#   source tool/deps/env.sh
_root=$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")/../.." && pwd)
_deps=${NOTIUM_DEPS:-$_root/third_party}
export CGO_ENABLED=1
export CGO_CFLAGS="-I$_deps/install/include"
export CGO_LDFLAGS="-L$_deps/install/lib"
export NOTIUM_WHISPER_TEST_MODEL="$_deps/src/whisper.cpp/models/for-tests-ggml-tiny.bin"
if [ "$(cat "$_deps/install/gpu" 2>/dev/null)" = vulkan ]; then
  export GOFLAGS="-tags=vulkan"
else
  unset GOFLAGS
fi
unset _root _deps
