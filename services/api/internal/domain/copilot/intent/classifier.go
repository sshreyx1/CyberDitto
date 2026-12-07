package intent

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"sort"
)

// ModelSHA256 pins the embedded model, like the attack catalog's hash
// (docs/adr/0006): retraining is a reviewed change to this constant. It is
// printed by `go run ./cmd/train-intent`.
const ModelSHA256 = "ed7bf68c1f5adbbc00ef01b4c12d37985c411db613d05df4eea72614076e8462"

// ConfidenceThreshold: below this top-class probability the Copilot asks
// the user to rephrase instead of guessing which tools to call.
const ConfidenceThreshold = 0.35

//go:embed model.json
var embeddedModel []byte

// Result is one classification.
type Result struct {
	Intent     Intent
	Confidence float64 // probability of Intent under the model (1 for a rule)
	// Rule is set when a deterministic safety rule decided the intent.
	Rule string
	// Clarify is set when the model was unsure and Intent fell back to
	// out_of_scope.
	Clarify bool
	// Predicted is the model's own top intent before any rule or
	// threshold applied; Alternatives are the next-best guesses.
	Predicted    Intent
	Alternatives []Scored
}

// Scored is an intent and its probability.
type Scored struct {
	Intent      Intent  `json:"intent"`
	Probability float64 `json:"probability"`
}

// Classifier wraps the verified, embedded model.
type Classifier struct {
	model     *Model
	sha       string
	verifyErr error
}

// Load parses and verifies the embedded model.
func Load() *Classifier { return load(embeddedModel, ModelSHA256) }

func load(data []byte, wantSHA string) *Classifier {
	sum := sha256.Sum256(data)
	c := &Classifier{sha: hex.EncodeToString(sum[:])}
	if c.sha != wantSHA {
		c.verifyErr = fmt.Errorf("intent model hash %s does not match the pinned %s", c.sha, wantSHA)
		return c
	}
	m, err := Unmarshal(data)
	if err != nil {
		c.verifyErr = err
		return c
	}
	c.model = m
	return c
}

// Verified reports whether the embedded model is the pinned one.
func (c *Classifier) Verified() (bool, string) {
	if c.verifyErr != nil {
		return false, c.verifyErr.Error()
	}
	return true, fmt.Sprintf("sha256 %s…, %d intents, trained on %d examples", c.sha[:12], len(c.model.Intents), c.model.Training.Examples)
}

// SHA256 is the embedded model's hash.
func (c *Classifier) SHA256() string { return c.sha }

// Classify routes text. Safety rules run first; an unverified model
// classifies everything as out_of_scope so nothing is ever routed by
// weights nobody reviewed.
func (c *Classifier) Classify(text string) Result {
	if why := UnsafeReason(text); why != "" {
		return Result{Intent: UnsafeRequest, Confidence: 1, Rule: why, Predicted: UnsafeRequest}
	}
	if c.model == nil {
		return Result{Intent: OutOfScope, Clarify: true, Predicted: OutOfScope}
	}
	return classifyWith(c.model, text)
}

func classifyWith(m *Model, text string) Result {
	p := m.Probabilities(text)
	scored := make([]Scored, len(p))
	for i, v := range p {
		scored[i] = Scored{Intent: m.Intents[i], Probability: v}
	}
	sort.SliceStable(scored, func(i, j int) bool { return scored[i].Probability > scored[j].Probability })
	top := scored[0]
	r := Result{Intent: top.Intent, Confidence: top.Probability, Predicted: top.Intent, Alternatives: scored[1:3]}
	if top.Probability < ConfidenceThreshold {
		r.Intent, r.Clarify = OutOfScope, true
	}
	return r
}
