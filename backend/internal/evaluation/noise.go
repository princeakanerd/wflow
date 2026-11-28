package evaluation

import (
	"encoding/binary"
	"math"
	"math/rand"
)

// AddNoise mixes white noise into a 16-bit WAV at the given signal-to-noise
// ratio in dB.
func AddNoise(wav []byte, snr float64, rng *rand.Rand) []byte {
	out := append([]byte(nil), wav...)
	start, end := dataChunk(out)
	if start < 0 {
		return out
	}
	var power float64
	n := (end - start) / 2
	for i := 0; i < n; i++ {
		s := float64(int16(binary.LittleEndian.Uint16(out[start+2*i:])))
		power += s * s
	}
	if n == 0 || power == 0 {
		return out
	}
	sigma := math.Sqrt(power/float64(n)) / math.Pow(10, snr/20)
	for i := 0; i < n; i++ {
		p := start + 2*i
		s := float64(int16(binary.LittleEndian.Uint16(out[p:]))) + rng.NormFloat64()*sigma
		s = math.Max(-32768, math.Min(32767, s))
		binary.LittleEndian.PutUint16(out[p:], uint16(int16(s)))
	}
	return out
}

func dataChunk(b []byte) (int, int) {
	for pos := 12; pos+8 <= len(b); {
		size := int(binary.LittleEndian.Uint32(b[pos+4 : pos+8]))
		if string(b[pos:pos+4]) == "data" {
			return pos + 8, min(len(b), pos+8+size)
		}
		pos += 8 + size + size%2
	}
	return -1, -1
}
