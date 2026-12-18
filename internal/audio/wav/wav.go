// Package wav lit les fichiers WAV mono à 16 kHz du banc d'essai (jeu
// FLEURS : flottants 32 bits ; enregistrements de référence : entiers
// 16 bits).
package wav

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// Read rend les échantillons d'un WAV mono 16 kHz, entre -1 et 1.
func Read(r io.Reader) ([]float32, error) {
	data, err := io.ReadAll(io.LimitReader(r, 1<<30))
	if err != nil {
		return nil, err
	}
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, errors.New("wav: pas un fichier WAV")
	}
	var (
		format, channels, bits uint16
		rate                   uint32
		haveFmt                bool
	)
	for off := 12; off+8 <= len(data); {
		id := string(data[off : off+4])
		size := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		body := data[off+8:]
		if size > len(body) {
			size = len(body) // Taille de données souvent fausse après un arrêt brutal.
		}
		body = body[:size]
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, errors.New("wav: bloc fmt trop court")
			}
			format = binary.LittleEndian.Uint16(body[0:])
			channels = binary.LittleEndian.Uint16(body[2:])
			rate = binary.LittleEndian.Uint32(body[4:])
			bits = binary.LittleEndian.Uint16(body[14:])
			if format == 0xFFFE && size >= 26 { // WAVE_FORMAT_EXTENSIBLE
				format = binary.LittleEndian.Uint16(body[24:])
			}
			haveFmt = true
		case "data":
			if !haveFmt {
				return nil, errors.New("wav: bloc data avant fmt")
			}
			if channels != 1 || rate != 16000 {
				return nil, fmt.Errorf("wav: %d canaux à %d Hz, attendu mono 16 kHz", channels, rate)
			}
			return samples(body, format, bits)
		}
		off += 8 + size + size%2
	}
	return nil, errors.New("wav: bloc data absent")
}

func samples(body []byte, format, bits uint16) ([]float32, error) {
	switch {
	case format == 3 && bits == 32:
		out := make([]float32, len(body)/4)
		if err := binary.Read(bytes.NewReader(body[:len(out)*4]), binary.LittleEndian, out); err != nil {
			return nil, err
		}
		for i, v := range out {
			if math.IsNaN(float64(v)) {
				out[i] = 0
			}
		}
		return out, nil
	case format == 1 && bits == 16:
		out := make([]float32, len(body)/2)
		for i := range out {
			out[i] = float32(int16(binary.LittleEndian.Uint16(body[2*i:]))) / 32768
		}
		return out, nil
	}
	return nil, fmt.Errorf("wav: format %d sur %d bits non pris en charge", format, bits)
}
