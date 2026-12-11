// Command collector is CyberDitto's read-only host collector
// (docs/MASTER_PLAN.md §5.10, replacing v1's scripts/config_collector.ps1).
// It makes no network calls unless --upload is given, and then exactly
// one: the snapshot it just wrote, sent to that CyberDitto server with an
// upload-only token. It never collects file contents, documents, browser
// data, credentials, tokens, event-log contents, clipboard data, or
// screenshots.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/collector/internal/collect"
	"github.com/sshreyx1/cyberditto/services/collector/internal/elevation"
	"github.com/sshreyx1/cyberditto/services/collector/internal/pseudonymise"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("collector", flag.ContinueOnError)
	fs.SetOutput(stderr)
	consent := fs.Bool("consent", false, "required to actually collect; without it, only --dry-run is allowed")
	dryRun := fs.Bool("dry-run", false, "print the manifest of what would be collected and exit without collecting anything")
	output := fs.String("output", "", "write the snapshot JSON to this path instead of stdout")
	pseudonymiseFlag := fs.Bool("pseudonymise", false, "replace the hostname and non-built-in account names with stable local placeholders before output")
	mapPath := fs.String("pseudonymise-map", "collector-pseudonymise-map.json", "where the local, reversible placeholder map is stored (0600; never upload this file)")
	uploadURL := fs.String("upload", "", "after collecting, send the snapshot to this CyberDitto server (e.g. https://cyberditto.example)")
	assetID := fs.String("asset", "", "with --upload: the asset ID the snapshot belongs to")
	token := fs.String("token", "", "with --upload: an upload-only token (or set CD_UPLOAD_TOKEN)")
	elevate := fs.Bool("elevate", false, "if not already elevated, relaunch through Windows' administrator (UAC) prompt with the same arguments and wait for it; needs --output or --upload, since the elevated run has its own window")
	sign := fs.Bool("sign", true, "sign the snapshot with this machine's Ed25519 key (kept in --key-dir; an elevated run creates it on first use)")
	budget := fs.Duration("budget", 0, "bound the whole collection (e.g. 15m); categories not read in time are reported unknown and the snapshot is still written (default: no bound beyond 2m per category)")
	keyDir := fs.String("key-dir", "", `where the machine signing key is kept (default %ProgramData%\CyberDitto\collector-key on Windows, /var/lib/cyberditto/collector-key elsewhere; the default needs an elevated run)`)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	tokenFromEnv := false
	if *token == "" {
		*token = os.Getenv("CD_UPLOAD_TOKEN")
		tokenFromEnv = *token != ""
	}
	if *uploadURL != "" {
		if err := checkUpload(*uploadURL, *assetID, *token); err != nil {
			fmt.Fprintf(stderr, "collector: %v\n", err)
			return 2
		}
	}

	collectors := collect.All()
	manifest := collect.Manifest(collectors)

	if *dryRun {
		printManifest(stdout, manifest)
		return 0
	}

	if !*consent {
		fmt.Fprintln(stderr, "collector: refusing to run without --consent. Here is exactly what would be collected:")
		printManifest(stderr, manifest)
		return 1
	}

	elevated, elevErr := isElevated()
	var elevatedOpt *bool
	if elevErr != nil {
		fmt.Fprintf(stderr, "collector: could not tell whether this run is elevated (%v); trying every category\n", elevErr)
		elevated = false
	} else {
		elevatedOpt = &elevated
	}
	if !elevated && elevErr == nil {
		if *elevate {
			if *output == "" && *uploadURL == "" {
				fmt.Fprintln(stderr, "collector: --elevate needs --output or --upload: the elevated run opens its own window, so its standard output is not shown here")
				return 2
			}
			cwd, err := os.Getwd()
			if err != nil {
				fmt.Fprintf(stderr, "collector: %v\n", err)
				return 1
			}
			fmt.Fprintln(stderr, "collector: asking Windows for administrator rights (answer the prompt to continue)")
			relaunchArgs := elevation.RelaunchArgs(args, cwd)
			// An elevated process may start in System32: pin the default
			// map path here, as RelaunchArgs does for paths given.
			given := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
			if *pseudonymiseFlag && !given["pseudonymise-map"] && !filepath.IsAbs(*mapPath) {
				relaunchArgs = append([]string{"--pseudonymise-map", filepath.Join(cwd, *mapPath)}, relaunchArgs...)
			}
			// The elevated process does not inherit this one's environment.
			if *uploadURL != "" && tokenFromEnv {
				relaunchArgs = append([]string{"--token", *token}, relaunchArgs...)
			}
			code, err := relaunch(relaunchArgs)
			if errors.Is(err, elevation.ErrDeclined) {
				fmt.Fprintln(stderr, "collector: the administrator prompt was declined; nothing was collected")
				return 1
			}
			if err != nil {
				fmt.Fprintf(stderr, "collector: %v\n", err)
				return 1
			}
			fmt.Fprintf(stderr, "collector: the elevated run finished with exit code %d\n", code)
			return code
		}
		fmt.Fprintln(stderr, "collector: not elevated: security.policy and audit.policy will be reported as needing an elevated run (run as Administrator or add --elevate)")
	}

	snap := collect.RunWith(context.Background(), collectors, time.Now, collect.Options{Elevated: elevatedOpt, Budget: *budget})

	if *pseudonymiseFlag {
		mapper, err := pseudonymise.LoadMapper(*mapPath)
		if err != nil {
			fmt.Fprintf(stderr, "collector: %v\n", err)
			return 1
		}
		if err := pseudonymiseSnapshot(&snap, mapper); err != nil {
			fmt.Fprintf(stderr, "collector: %v\n", err)
			return 1
		}
		if err := mapper.Save(*mapPath); err != nil {
			fmt.Fprintf(stderr, "collector: %v\n", err)
			return 1
		}
	}

	// Signing comes last, over the document exactly as it will be written
	// (after pseudonymisation).
	if *sign {
		if key := machineKey(*keyDir, elevated, stderr); key != nil {
			if err := signSnapshot(&snap, key); err != nil {
				fmt.Fprintf(stderr, "collector: sign snapshot: %v\n", err)
				return 1
			}
		}
	}

	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "collector: encode snapshot: %v\n", err)
		return 1
	}
	digest := sha256.Sum256(data)

	if *output == "" {
		if _, err := stdout.Write(append(data, '\n')); err != nil {
			fmt.Fprintf(stderr, "collector: write snapshot: %v\n", err)
			return 1
		}
	} else {
		if err := os.WriteFile(*output, data, 0o644); err != nil {
			fmt.Fprintf(stderr, "collector: write snapshot: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "wrote %s\n", *output)
	}
	fmt.Fprintf(stderr, "sha256: %s\n", hex.EncodeToString(digest[:]))

	if *uploadURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		id, err := upload(ctx, http.DefaultClient, *uploadURL, *assetID, *token, data, hex.EncodeToString(digest[:]))
		if err != nil {
			fmt.Fprintf(stderr, "collector: upload: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "uploaded snapshot %s\n", id)
	}
	return 0
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func checkUpload(server, asset, token string) error {
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("--upload must be an http(s) URL, got %q", server)
	}
	// The token and the snapshot travel in the request: plain http only to
	// this machine.
	if u.Scheme == "http" {
		h := strings.ToLower(u.Hostname())
		if h != "localhost" && h != "127.0.0.1" && h != "::1" {
			return fmt.Errorf("--upload over plain http is allowed only to this machine; use https://")
		}
	}
	if !uuidPattern.MatchString(asset) {
		return fmt.Errorf("--upload needs --asset with the asset's ID")
	}
	if !strings.HasPrefix(token, "cdt_") {
		return fmt.Errorf("--upload needs an upload token (--token or CD_UPLOAD_TOKEN)")
	}
	return nil
}

// upload sends the snapshot exactly as written, with its digest so the
// server can check it arrived intact, and returns the new snapshot's ID.
func upload(ctx context.Context, client *http.Client, server, asset, token string, data []byte, digest string) (string, error) {
	endpoint := strings.TrimRight(server, "/") + "/api/v1/assets/" + asset + "/snapshots"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Snapshot-SHA256", digest)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusCreated {
		var p struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(body, &p)
		return "", fmt.Errorf("server answered %d %s %s", resp.StatusCode, p.Title, p.Detail)
	}
	var snap struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &snap)
	return snap.ID, nil
}

func printManifest(w io.Writer, manifest []collect.CategoryInfo) {
	fmt.Fprintln(w, "This collector will read the following, and nothing else:")
	for _, c := range manifest {
		fmt.Fprintf(w, "  - %-18s %s\n", c.ID, c.Description)
	}
	fmt.Fprintln(w, "It never reads file contents, documents, browser data, credentials, tokens, event-log contents, the clipboard, or screenshots, and makes no network calls unless --upload is given (then only to send this snapshot).")
}
