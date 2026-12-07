package intent

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// TrainConfig fixes every source of variation in training. The same
// config and data always produce the same model bytes (on the same
// floating-point implementation: CI's linux/amd64 is the reference).
type TrainConfig struct {
	Dims         int
	Epochs       int
	LearningRate float64
	L2           float64
	Seed         uint64
}

// DefaultConfig is what cmd/train-intent and the reproducibility test use.
var DefaultConfig = TrainConfig{Dims: 4096, Epochs: 40, LearningRate: 0.5, L2: 1e-5, Seed: 20261207}

// Train fits the model with plain SGD on the softmax cross-entropy loss,
// visiting examples in a seeded shuffled order each epoch. data is the raw
// training file, hashed into the model's provenance record.
func Train(examples []Example, data []byte, cfg TrainConfig) (*Model, error) {
	if len(examples) == 0 {
		return nil, errors.New("intent: no training examples")
	}
	classOf := map[Intent]int{}
	for i, in := range All {
		classOf[in] = i
	}
	xs := make([]Sparse, len(examples))
	ys := make([]int, len(examples))
	for i, ex := range examples {
		c, ok := classOf[ex.Intent]
		if !ok {
			return nil, errors.New("intent: example with unknown intent " + string(ex.Intent))
		}
		xs[i] = Featurize(ex.Text, cfg.Dims)
		ys[i] = c
	}

	w := make([][]float64, len(All))
	for c := range w {
		w[c] = make([]float64, cfg.Dims+1)
	}
	rng := splitmix64(cfg.Seed)
	order := make([]int, len(examples))
	for i := range order {
		order[i] = i
	}
	for epoch := 0; epoch < cfg.Epochs; epoch++ {
		// Fisher-Yates with the seeded generator.
		for i := len(order) - 1; i > 0; i-- {
			j := int(rng.next() % uint64(i+1))
			order[i], order[j] = order[j], order[i]
		}
		lr := cfg.LearningRate / (1 + 0.1*float64(epoch))
		for _, n := range order {
			x := xs[n]
			p := softmax(logits(w, cfg.Dims, x))
			for c := range w {
				g := p[c]
				if c == ys[n] {
					g -= 1
				}
				row := w[c]
				// Explicit float64 conversions stop the compiler fusing
				// multiply-adds on architectures that support FMA, which
				// would change the low bits of the result.
				row[cfg.Dims] = float64(row[cfg.Dims] - float64(lr*g))
				for k, i := range x.Index {
					grad := float64(float64(g*x.Value[k]) + float64(cfg.L2*row[i]))
					row[i] = float64(row[i] - float64(lr*grad))
				}
			}
		}
	}

	sum := sha256.Sum256(data)
	m := &Model{
		Format: Format, FeatureVersion: FeatureVersion, Dims: cfg.Dims, Intents: append([]Intent(nil), All...),
		Training: TrainInfo{
			Examples: len(examples), DataSHA256: hex.EncodeToString(sum[:]),
			Epochs: cfg.Epochs, LearningRate: cfg.LearningRate, L2: cfg.L2, Seed: cfg.Seed,
		},
	}
	m.quantise(w)
	return m, nil
}

type splitmix struct{ s uint64 }

func splitmix64(seed uint64) *splitmix { return &splitmix{s: seed} }

func (r *splitmix) next() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}
