package intent

// Miss is one held-out example the classifier got wrong.
type Miss struct {
	Text       string
	Want, Got  Intent
	Confidence float64
}

// Evaluation is held-out accuracy, measured through the same path the
// Copilot uses (safety rules, then model, then confidence threshold).
type Evaluation struct {
	Total, Correct int
	Accuracy       float64
	Misses         []Miss
}

// Evaluate classifies every example with m.
func Evaluate(m *Model, examples []Example) Evaluation {
	c := &Classifier{model: m}
	var e Evaluation
	for _, ex := range examples {
		r := c.Classify(ex.Text)
		e.Total++
		if r.Intent == ex.Intent {
			e.Correct++
		} else {
			e.Misses = append(e.Misses, Miss{Text: ex.Text, Want: ex.Intent, Got: r.Intent, Confidence: r.Confidence})
		}
	}
	if e.Total > 0 {
		e.Accuracy = float64(e.Correct) / float64(e.Total)
	}
	return e
}
