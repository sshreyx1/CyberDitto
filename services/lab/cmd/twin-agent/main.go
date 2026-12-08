// Command twin-agent runs inside a lab twin (Windows) and executes signed
// jobs from the control plane, relayed by labd (MASTER_PLAN §5.11).
// It must never be run on a real machine: its config only exists on a
// twin's guest-tools CD, and it refuses to start without one.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/agent"
)

func main() {
	cfgPath := flag.String("config", `C:\CyberDitto\agent.json`, "agent config written by labd")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := agent.LoadConfig(*cfgPath)
	if err != nil {
		log.Error("no usable agent config; this binary only runs inside a CyberDitto lab twin", "error", err)
		os.Exit(1)
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = `C:\CyberDitto\work`
	}
	a, err := agent.New(cfg, agent.Windows{}, log)
	if err != nil {
		log.Error("agent init", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	log.Info("twin agent started", "twin", cfg.TwinID, "version", agent.Version)
	// Before any job: make sure nothing a replicated configuration sets
	// (execution policy, firewall, ASR) can stop this agent next boot.
	// In the background, so a slow first PowerShell start never delays the
	// agent's hello; apply_config runs it again once a configuration lands.
	go func() {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		if err := (agent.Windows{}).ProtectLab(pctx); err != nil {
			log.Warn("lab protection", "error", err)
		}
	}()
	a.Run(ctx)
}
