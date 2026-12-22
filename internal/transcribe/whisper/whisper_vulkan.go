//go:build vulkan && !windows

package whisper

// Liaison du pilote Vulkan, quand whisper.cpp a été compilé avec
// GPU=vulkan (tool/deps/build.sh). --no-as-needed garde la bibliothèque
// même si l'éditeur de liens la voit avant l'archive qui l'utilise.

/*
#cgo LDFLAGS: -Wl,--no-as-needed -lvulkan
*/
import "C"
