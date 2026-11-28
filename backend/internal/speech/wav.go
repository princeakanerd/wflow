package speech

import (
	"encoding/binary"
	"errors"
)

// WAVInfo describes a PCM WAV payload.
type WAVInfo struct {
	SampleRate int
	Channels   int
	Bits       int
	Seconds    float64
}

// InspectWAV validates a RIFF/WAVE payload and computes its duration from the
// header and the bytes actually present, so a forged size field cannot make
// an oversized upload look short [AUD-007, SEC-009].
func InspectWAV(b []byte) (WAVInfo, error) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return WAVInfo{}, errors.New("not a RIFF/WAVE file")
	}
	var info WAVInfo
	var byteRate int
	for pos := 12; pos+8 <= len(b); {
		id := string(b[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(b[pos+4 : pos+8]))
		body := pos + 8
		available := len(b) - body
		if size > available || size < 0 {
			size = available
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return WAVInfo{}, errors.New("malformed fmt chunk")
			}
			info.Channels = int(binary.LittleEndian.Uint16(b[body+2:]))
			info.SampleRate = int(binary.LittleEndian.Uint32(b[body+4:]))
			byteRate = int(binary.LittleEndian.Uint32(b[body+8:]))
			info.Bits = int(binary.LittleEndian.Uint16(b[body+14:]))
		case "data":
			if byteRate <= 0 {
				return WAVInfo{}, errors.New("data chunk precedes a valid fmt chunk")
			}
			info.Seconds = float64(size) / float64(byteRate)
			return info, nil
		}
		pos = body + size + size%2
	}
	return WAVInfo{}, errors.New("no data chunk")
}

// RepairWAVSizes rewrites the RIFF and data size fields from the actual
// length. Engines that stream WAV to stdout (eSpeak NG) leave them unset.
func RepairWAVSizes(b []byte) []byte {
	if len(b) < 44 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return b
	}
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
	for pos := 12; pos+8 <= len(b); {
		id := string(b[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(b[pos+4 : pos+8]))
		if id == "data" {
			binary.LittleEndian.PutUint32(b[pos+4:pos+8], uint32(len(b)-pos-8))
			return b
		}
		if size < 0 || pos+8+size > len(b) {
			return b
		}
		pos += 8 + size + size%2
	}
	return b
}

// EncodeWAV wraps 16-bit mono PCM samples in a canonical 44-byte WAV header.
func EncodeWAV(samples []int16, rate int) []byte {
	data := len(samples) * 2
	b := make([]byte, 44+data)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(data))
	for i, s := range samples {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(s))
	}
	return b
}

// DecodePCM16 reads a WAV payload's 16-bit mono samples and sample rate.
func DecodePCM16(b []byte) ([]int16, int, error) {
	info, err := InspectWAV(b)
	if err != nil {
		return nil, 0, err
	}
	if info.Bits != 16 || info.Channels != 1 {
		return nil, 0, errors.New("want 16-bit mono PCM")
	}
	for pos := 12; pos+8 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[pos+4 : pos+8]))
		body := pos + 8
		if size > len(b)-body || size < 0 {
			size = len(b) - body
		}
		if string(b[pos:pos+4]) == "data" {
			out := make([]int16, size/2)
			for i := range out {
				out[i] = int16(binary.LittleEndian.Uint16(b[body+2*i:]))
			}
			return out, info.SampleRate, nil
		}
		pos = body + size + size%2
	}
	return nil, 0, errors.New("no data chunk")
}
