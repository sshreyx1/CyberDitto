package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"

	"github.com/sshreyx1/cyberditto/services/collector/internal/collect"
	"github.com/sshreyx1/cyberditto/services/collector/internal/pseudonymise"
	"github.com/sshreyx1/cyberditto/services/collector/internal/snapshot"
)

// firstUserRID: RIDs below 1000 are Windows' built-in accounts
// (Administrator, Guest, DefaultAccount, ...), whose names identify no one;
// accounts somebody created start at 1000.
const firstUserRID = 1000

// pseudonymiseSnapshot replaces the hostname and the names of non-built-in
// local accounts with placeholders from m, in place: in the account list
// itself, and anywhere else those names appear (group members, user
// rights, scheduled task accounts, profile paths in Defender exclusions,
// registry data, ...).
func pseudonymiseSnapshot(snap *snapshot.Snapshot, m *pseudonymise.Mapper) error {
	replacements := map[string]string{}
	original := snap.Hostname
	host, err := m.Replace("HOST", snap.Hostname)
	if err != nil {
		return err
	}
	snap.Hostname = host
	if original != "" {
		replacements[original] = host
	}

	if field, ok := snap.Fields["accounts.local_users"]; ok {
		if users, ok := field.Value.([]collect.LocalUser); ok {
			out := make([]collect.LocalUser, len(users))
			for i, u := range users {
				if u.RID >= firstUserRID {
					name, err := m.Replace("USER", u.Name)
					if err != nil {
						return err
					}
					replacements[u.Name] = name
					u.Name = name
				}
				out[i] = u
			}
			field.Value = out
			snap.Fields["accounts.local_users"] = field
		}
	}
	return replaceEverywhere(snap, replacements)
}

// minReplaceLen keeps very short names (which would match inside ordinary
// words) from being rewritten across the whole snapshot.
const minReplaceLen = 3

// replaceEverywhere rewrites every other field's JSON, replacing each
// original value as a whole word, case-insensitively.
func replaceEverywhere(snap *snapshot.Snapshot, replacements map[string]string) error {
	var originals []string
	for o := range replacements {
		if len(o) >= minReplaceLen {
			originals = append(originals, o)
		}
	}
	if len(originals) == 0 {
		return nil
	}
	// Longest first, so "bob-admin" is replaced before "bob".
	sort.Slice(originals, func(i, j int) bool { return len(originals[i]) > len(originals[j]) })
	patterns := make([]*regexp.Regexp, len(originals))
	for i, o := range originals {
		patterns[i] = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_.-])` + regexp.QuoteMeta(o) + `($|[^A-Za-z0-9_-])`)
	}
	for id, field := range snap.Fields {
		if id == "accounts.local_users" || field.Value == nil {
			continue
		}
		raw, err := json.Marshal(field.Value)
		if err != nil {
			return fmt.Errorf("pseudonymise %s: %w", id, err)
		}
		text := string(raw)
		for i, p := range patterns {
			ph := replacements[originals[i]]
			// Run twice: adjacent matches share a boundary character.
			for range 2 {
				text = p.ReplaceAllString(text, "${1}"+ph+"${2}")
			}
		}
		if text != string(raw) {
			field.Value = json.RawMessage(text)
			snap.Fields[id] = field
		}
	}
	return nil
}
