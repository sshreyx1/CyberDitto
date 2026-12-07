// Command train-intent trains the Copilot's intent router from the
// hand-written examples and writes the embedded model file
// (docs/adr/0015). Training is deterministic: rerunning it on unchanged
// data reproduces model.json byte for byte, which a test checks.
//
//	go run ./cmd/train-intent            # from services/api
//
// After retraining, copy the printed SHA-256 into intent.ModelSHA256.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot/intent"
)

func main() {
	dir := flag.String("dir", filepath.Join("internal", "domain", "copilot", "intent"), "intent package directory (holds data/ and model.json)")
	flag.Parse()
	if err := run(*dir); err != nil {
		fmt.Fprintln(os.Stderr, "train-intent:", err)
		os.Exit(1)
	}
}

func run(dir string) error {
	trainData, err := os.ReadFile(filepath.Join(dir, "data", "train.jsonl"))
	if err != nil {
		return err
	}
	testData, err := os.ReadFile(filepath.Join(dir, "data", "test.jsonl"))
	if err != nil {
		return err
	}
	train, err := intent.ParseJSONL(trainData)
	if err != nil {
		return fmt.Errorf("train.jsonl: %w", err)
	}
	test, err := intent.ParseJSONL(testData)
	if err != nil {
		return fmt.Errorf("test.jsonl: %w", err)
	}
	m, err := intent.Train(train, trainData, intent.DefaultConfig)
	if err != nil {
		return err
	}
	out, err := m.Marshal()
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "model.json"), out, 0o644); err != nil {
		return err
	}
	eval := intent.Evaluate(m, test)
	sum := sha256.Sum256(out)
	fmt.Printf("trained on %d examples, model is %d bytes\n", len(train), len(out))
	fmt.Printf("held-out accuracy: %.3f (%d/%d)\n", eval.Accuracy, eval.Correct, eval.Total)
	for _, miss := range eval.Misses {
		fmt.Printf("  miss: %-55q want %-20s got %s (%.2f)\n", miss.Text, miss.Want, miss.Got, miss.Confidence)
	}
	fmt.Printf("model sha256: %s\n", hex.EncodeToString(sum[:]))
	return nil
}
