package wav

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func build(format, channels uint16, rate uint32, bits uint16, data []byte) []byte {
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, format)
	binary.Write(&b, binary.LittleEndian, channels)
	binary.Write(&b, binary.LittleEndian, rate)
	binary.Write(&b, binary.LittleEndian, rate*uint32(channels*bits/8))
	binary.Write(&b, binary.LittleEndian, channels*bits/8)
	binary.Write(&b, binary.LittleEndian, bits)
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

func TestFloat32LikeFLEURS(t *testing.T) {
	var data bytes.Buffer
	binary.Write(&data, binary.LittleEndian, []float32{0.5, -0.25})
	got, err := Read(bytes.NewReader(build(3, 1, 16000, 32, data.Bytes())))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 0.5 || got[1] != -0.25 {
		t.Errorf("got %v", got)
	}
}

func TestPCM16(t *testing.T) {
	var data bytes.Buffer
	binary.Write(&data, binary.LittleEndian, []int16{16384, -32768})
	got, err := Read(bytes.NewReader(build(1, 1, 16000, 16, data.Bytes())))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 0.5 || got[1] != -1 {
		t.Errorf("got %v", got)
	}
}

func TestRejectsOtherRates(t *testing.T) {
	if _, err := Read(bytes.NewReader(build(1, 2, 44100, 16, make([]byte, 8)))); err == nil {
		t.Error("stéréo 44,1 kHz acceptée")
	}
}
