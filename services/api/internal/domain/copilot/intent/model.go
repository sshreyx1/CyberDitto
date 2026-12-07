package intent

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// Format identifies the model file layout.
const Format = "cyberditto-intent-linear/1"

// Model is a trained multinomial logistic-regression classifier. Weights
// are quantised to int16 with one shared scale so the file is small and
// its bytes are exactly reproducible; inference uses the dequantised
// values, so what is tested is what ships.
type Model struct {
	Format         string   `json:"format"`
	FeatureVersion int      `json:"feature_version"`
	Dims           int      `json:"dims"`
	Intents        []Intent `json:"intents"`
	Scale          float64  `json:"scale"`
	// Weights holds, per intent (same order as Intents), Dims weights then
	// the bias, as little-endian int16, base64-encoded.
	Weights  []string  `json:"weights"`
	Training TrainInfo `json:"training"`

	w [][]float64 // dequantised, [class][Dims+1]
}

// TrainInfo records how the model was produced, so a reviewer can rebuild
// it and compare bytes.
type TrainInfo struct {
	Examples     int     `json:"examples"`
	DataSHA256   string  `json:"data_sha256"`
	Epochs       int     `json:"epochs"`
	LearningRate float64 `json:"learning_rate"`
	L2           float64 `json:"l2"`
	Seed         uint64  `json:"seed"`
}

// Marshal renders the model deterministically (single line, no trailing
// newline, so line-ending conversion can't change its bytes).
func (m *Model) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// Unmarshal parses and validates a model file.
func Unmarshal(data []byte) (*Model, error) {
	var m Model
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("intent: model does not parse: %w", err)
	}
	if m.Format != Format {
		return nil, fmt.Errorf("intent: model format %q, want %q", m.Format, Format)
	}
	if m.FeatureVersion != FeatureVersion {
		return nil, fmt.Errorf("intent: model feature version %d, want %d", m.FeatureVersion, FeatureVersion)
	}
	if m.Dims <= 0 || len(m.Intents) == 0 || len(m.Weights) != len(m.Intents) {
		return nil, errors.New("intent: model shape is inconsistent")
	}
	for _, in := range m.Intents {
		if !in.Valid() {
			return nil, fmt.Errorf("intent: model has unknown intent %q", in)
		}
	}
	m.w = make([][]float64, len(m.Intents))
	for c, enc := range m.Weights {
		raw, err := base64.StdEncoding.DecodeString(enc)
		if err != nil {
			return nil, fmt.Errorf("intent: weights for %s: %w", m.Intents[c], err)
		}
		if len(raw) != 2*(m.Dims+1) {
			return nil, fmt.Errorf("intent: weights for %s have %d bytes, want %d", m.Intents[c], len(raw), 2*(m.Dims+1))
		}
		row := make([]float64, m.Dims+1)
		for i := range row {
			row[i] = float64(int16(binary.LittleEndian.Uint16(raw[2*i:]))) * m.Scale
		}
		m.w[c] = row
	}
	return &m, nil
}

// quantise fills Scale and Weights from float weights and sets w to the
// dequantised values the encoded model will produce on load.
func (m *Model) quantise(w [][]float64) {
	maxAbs := 0.0
	for _, row := range w {
		for _, v := range row {
			maxAbs = math.Max(maxAbs, math.Abs(v))
		}
	}
	m.Scale = 1
	if maxAbs > 0 {
		m.Scale = maxAbs / math.MaxInt16
	}
	m.Weights = make([]string, len(w))
	m.w = make([][]float64, len(w))
	for c, row := range w {
		raw := make([]byte, 2*len(row))
		deq := make([]float64, len(row))
		for i, v := range row {
			q := int16(math.Round(v / m.Scale))
			binary.LittleEndian.PutUint16(raw[2*i:], uint16(q))
			deq[i] = float64(q) * m.Scale
		}
		m.Weights[c] = base64.StdEncoding.EncodeToString(raw)
		m.w[c] = deq
	}
}

// Probabilities returns the softmax distribution over m.Intents.
func (m *Model) Probabilities(text string) []float64 {
	return m.probs(Featurize(text, m.Dims))
}

func (m *Model) probs(x Sparse) []float64 {
	return softmax(logits(m.w, m.Dims, x))
}

func logits(w [][]float64, dims int, x Sparse) []float64 {
	z := make([]float64, len(w))
	for c, row := range w {
		s := row[dims] // bias
		for k, i := range x.Index {
			s = float64(s + float64(row[i]*x.Value[k]))
		}
		z[c] = s
	}
	return z
}

func softmax(z []float64) []float64 {
	maxZ := z[0]
	for _, v := range z[1:] {
		maxZ = math.Max(maxZ, v)
	}
	var sum float64
	p := make([]float64, len(z))
	for i, v := range z {
		p[i] = math.Exp(v - maxZ)
		sum += p[i]
	}
	for i := range p {
		p[i] /= sum
	}
	return p
}
