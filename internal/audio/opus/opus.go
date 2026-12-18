// Package opus décode un flux Opus en PCM 16 kHz mono, la fréquence
// attendue par les moteurs de transcription. libopus sait décoder
// directement à 16 kHz et réduire la stéréo en mono : aucun
// rééchantillonnage n'est nécessaire.
//
// libopus est compilée depuis la copie sous l'organisation notium
// (tool/deps), puis liée statiquement.
package opus

/*
#cgo LDFLAGS: -lopus -lm
#include <opus/opus.h>
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/notium/notium-bg/internal/audio/ogg"
)

// SampleRate est la fréquence des échantillons rendus par [Decode].
const SampleRate = 16000

// maxFrame est la plus longue trame Opus (120 ms) à 16 kHz.
const maxFrame = SampleRate * 120 / 1000

// Decode rend les échantillons du flux [s], en 16 kHz mono, entre -1 et 1.
// Le pré-skip de l'en-tête et le remplissage de la dernière trame sont
// retirés.
func Decode(s *ogg.Stream) ([]float32, error) {
	var cerr C.int
	dec := C.opus_decoder_create(SampleRate, 1, &cerr)
	if cerr != C.OPUS_OK || dec == nil {
		return nil, fmt.Errorf("opus : création du décodeur : %s", C.GoString(C.opus_strerror(cerr)))
	}
	defer C.opus_decoder_destroy(dec)

	out := make([]float32, 0, s.Samples48k()/3+maxFrame)
	frame := make([]float32, maxFrame)
	for i, p := range s.Packets {
		var data *C.uchar
		if len(p) > 0 {
			data = (*C.uchar)(unsafe.Pointer(&p[0]))
		}
		n := C.opus_decode_float(dec, data, C.opus_int32(len(p)),
			(*C.float)(unsafe.Pointer(&frame[0])), maxFrame, 0)
		if n < 0 {
			return nil, fmt.Errorf("opus : paquet %d : %s", i, C.GoString(C.opus_strerror(n)))
		}
		out = append(out, frame[:n]...)
	}

	skip := s.PreSkip / 3
	if skip > len(out) {
		skip = len(out)
	}
	out = out[skip:]
	if want := int(s.Samples48k() / 3); s.Granule > 0 && want < len(out) {
		out = out[:want]
	}
	return out, nil
}
