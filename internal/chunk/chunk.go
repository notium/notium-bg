// Package chunk découpe un enregistrement en tronçons d'une trentaine de
// secondes, coupés sur les silences. Chaque tronçon transcrit est gardé dans
// l'état local : après un arrêt, la transcription reprend au tronçon suivant
// (CA-BG-5).
package chunk

// SampleRate est la fréquence des échantillons découpés (16 kHz mono).
const SampleRate = 16000

const (
	// Min et Max bornent la longueur d'un tronçon, en échantillons : la
	// coupe se fait au passage le plus calme entre les deux. 30 secondes
	// est la fenêtre native de Whisper.
	Min = 20 * SampleRate
	Max = 30 * SampleRate
	// frame est la longueur, en échantillons, des passages comparés (100 ms).
	frame = SampleRate / 10
)

// Next rend la fin du tronçon qui commence à [from] : la fin de [pcm] s'il
// en reste au plus Max, sinon le milieu du passage de 100 ms le plus calme
// entre from+Min et from+Max.
func Next(pcm []float32, from int) int {
	if len(pcm)-from <= Max {
		return len(pcm)
	}
	best, bestEnergy := from+Max, float64(-1)
	for start := from + Min; start+frame <= from+Max; start += frame / 2 {
		var e float64
		for _, s := range pcm[start : start+frame] {
			e += float64(s) * float64(s)
		}
		if bestEnergy < 0 || e < bestEnergy {
			best, bestEnergy = start+frame/2, e
		}
	}
	return best
}
