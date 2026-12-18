package ogg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadsOpusRecording(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "testdata", "sine440_2s.ogg"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := Read(f)
	if err != nil {
		t.Fatal(err)
	}
	if s.Channels != 1 {
		t.Errorf("Channels = %d", s.Channels)
	}
	if s.PreSkip == 0 {
		t.Error("PreSkip nul")
	}
	if got := s.Samples48k(); got != 96000 {
		t.Errorf("Samples48k = %d, attendu 96000 (2 s)", got)
	}
	if len(s.Packets) < 100 { // Trames de 20 ms : 100 pour 2 s.
		t.Errorf("%d paquets", len(s.Packets))
	}
}

// page construit une page Ogg valide pour les tests.
func page(serial uint32, seq uint32, granule int64, flags byte, packets ...[]byte) []byte {
	var lacing, body []byte
	for _, p := range packets {
		n := len(p)
		for n >= 255 {
			lacing = append(lacing, 255)
			n -= 255
		}
		lacing = append(lacing, byte(n))
		body = append(body, p...)
	}
	h := make([]byte, 27)
	copy(h, "OggS")
	h[5] = flags
	binary.LittleEndian.PutUint64(h[6:], uint64(granule))
	binary.LittleEndian.PutUint32(h[14:], serial)
	binary.LittleEndian.PutUint32(h[18:], seq)
	h[26] = byte(len(lacing))
	pg := append(append(h, lacing...), body...)
	binary.LittleEndian.PutUint32(pg[22:], pageCRC(pg))
	return pg
}

func opusHead(channels byte, preSkip uint16) []byte {
	h := []byte("OpusHead\x01")
	h = append(h, channels)
	h = binary.LittleEndian.AppendUint16(h, preSkip)
	h = binary.LittleEndian.AppendUint32(h, 48000)
	return append(h, 0, 0, 0)
}

func TestLongPacketsAndOtherStreams(t *testing.T) {
	long := bytes.Repeat([]byte{7}, 600) // Trois segments : 255 + 255 + 90.
	var file []byte
	file = append(file, page(1, 0, 0, 2, opusHead(1, 312))...)
	file = append(file, page(9, 0, 0, 2, []byte("autre flux"))...)
	file = append(file, page(1, 1, 0, 0, []byte("OpusTags"))...)
	file = append(file, page(1, 2, 1272, 4, []byte{1, 2}, long)...)

	s, err := parse(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Packets) != 2 || !bytes.Equal(s.Packets[1], long) {
		t.Fatalf("paquets = %d, attendu le paquet long intact", len(s.Packets))
	}
	if s.PreSkip != 312 || s.Samples48k() != 960 {
		t.Errorf("PreSkip %d, Samples48k %d", s.PreSkip, s.Samples48k())
	}
}

func TestRejectsDamagedFiles(t *testing.T) {
	good := append(page(1, 0, 0, 2, opusHead(1, 312)), page(1, 1, 0, 0, []byte("OpusTags"))...)

	corrupted := append([]byte(nil), good...)
	corrupted[30] ^= 0xFF
	if _, err := parse(corrupted); !errors.Is(err, ErrCRC) {
		t.Errorf("page altérée : %v", err)
	}
	if _, err := parse(good[:len(good)-3]); err == nil {
		t.Error("fichier tronqué accepté")
	}
	if _, err := parse([]byte("RIFF....WAVE")); !errors.Is(err, ErrNotOgg) {
		t.Errorf("WAV : %v", err)
	}
	vorbis := append(page(1, 0, 0, 2, []byte("\x01vorbis....")), page(1, 1, 0, 0, []byte("x"))...)
	if _, err := parse(vorbis); !errors.Is(err, ErrNotOpus) {
		t.Errorf("Vorbis : %v", err)
	}
}
