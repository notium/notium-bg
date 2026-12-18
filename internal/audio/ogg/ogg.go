// Package ogg lit un flux Opus dans un conteneur Ogg (RFC 3533, RFC 7845),
// le format des enregistrements de Notium : `.notium_voice/…/*.ogg`.
//
// Seul le premier flux logique est lu ; les pages des autres flux, s'il y en
// a, sont ignorées.
package ogg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Stream est un flux Opus extrait d'un fichier Ogg.
type Stream struct {
	// Channels est le nombre de canaux annoncé par l'en-tête OpusHead.
	Channels int
	// PreSkip est le nombre d'échantillons à 48 kHz à retirer au début.
	PreSkip int
	// InputRate est la fréquence d'origine, pour information (0 si inconnue).
	InputRate int
	// Packets sont les paquets Opus, dans l'ordre.
	Packets [][]byte
	// Granule est la position du dernier échantillon à 48 kHz (pré-skip
	// compris), lue sur la dernière page.
	Granule int64
}

// Samples48k rend le nombre d'échantillons utiles à 48 kHz.
func (s *Stream) Samples48k() int64 {
	if n := s.Granule - int64(s.PreSkip); n > 0 {
		return n
	}
	return 0
}

// Erreurs de format.
var (
	ErrNotOgg  = errors.New("ogg: pas un fichier Ogg")
	ErrNotOpus = errors.New("ogg: le flux n'est pas de l'Opus")
	ErrCRC     = errors.New("ogg: somme de contrôle invalide")
)

// MaxSize borne la taille d'un fichier lu (environ 30 heures à 32 kbit/s) :
// un fichier plus gros est refusé plutôt que chargé en mémoire.
const MaxSize = 512 << 20

// crcTable est le CRC-32 de Ogg : polynôme 0x04C11DB7, sans réflexion
// (différent de celui de hash/crc32).
var crcTable = func() *[256]uint32 {
	var t [256]uint32
	for i := range t {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = r<<1 ^ 0x04C11DB7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return &t
}()

func pageCRC(page []byte) uint32 {
	var c uint32
	for _, b := range page {
		c = c<<8 ^ crcTable[byte(c>>24)^b]
	}
	return c
}

// Read lit tout le flux Opus de [r].
func Read(r io.Reader) (*Stream, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxSize {
		return nil, fmt.Errorf("ogg: fichier de plus de %d octets", MaxSize)
	}
	return parse(data)
}

func parse(data []byte) (*Stream, error) {
	if !bytes.HasPrefix(data, []byte("OggS")) {
		return nil, ErrNotOgg
	}
	var (
		serial  uint32
		started bool
		packets [][]byte
		partial []byte
		granule int64
	)
	for off := 0; off < len(data); {
		if len(data)-off < 27 || string(data[off:off+4]) != "OggS" {
			return nil, fmt.Errorf("ogg: page invalide à l'octet %d", off)
		}
		h := data[off : off+27]
		if h[4] != 0 {
			return nil, fmt.Errorf("ogg: version %d inconnue", h[4])
		}
		nseg := int(h[26])
		if len(data)-off < 27+nseg {
			return nil, io.ErrUnexpectedEOF
		}
		lacing := data[off+27 : off+27+nseg]
		bodyLen := 0
		for _, l := range lacing {
			bodyLen += int(l)
		}
		end := off + 27 + nseg + bodyLen
		if end > len(data) {
			return nil, io.ErrUnexpectedEOF
		}
		page := data[off:end]

		want := binary.LittleEndian.Uint32(h[22:26])
		check := append([]byte(nil), page...)
		clear(check[22:26])
		if pageCRC(check) != want {
			return nil, ErrCRC
		}

		pageSerial := binary.LittleEndian.Uint32(h[14:18])
		if !started {
			serial, started = pageSerial, true
		}
		if pageSerial == serial {
			if g := int64(binary.LittleEndian.Uint64(h[6:14])); g != -1 {
				granule = g
			}
			body := page[27+nseg:]
			pos := 0
			for _, l := range lacing {
				partial = append(partial, body[pos:pos+int(l)]...)
				pos += int(l)
				if l < 255 {
					packets = append(packets, partial)
					partial = nil
				}
			}
		}
		off = end
	}
	if len(packets) < 2 {
		return nil, ErrNotOpus
	}

	head := packets[0]
	if len(head) < 19 || string(head[:8]) != "OpusHead" {
		return nil, ErrNotOpus
	}
	if head[8]>>4 != 0 {
		return nil, fmt.Errorf("ogg: version OpusHead %d non prise en charge", head[8])
	}
	if !bytes.HasPrefix(packets[1], []byte("OpusTags")) {
		return nil, ErrNotOpus
	}
	s := &Stream{
		Channels:  int(head[9]),
		PreSkip:   int(binary.LittleEndian.Uint16(head[10:12])),
		InputRate: int(binary.LittleEndian.Uint32(head[12:16])),
		Packets:   packets[2:],
		Granule:   granule,
	}
	if s.Channels < 1 || s.Channels > 2 {
		return nil, fmt.Errorf("ogg: %d canaux non pris en charge", s.Channels)
	}
	return s, nil
}
