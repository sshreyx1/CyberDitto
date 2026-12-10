# 0024: Pinned MITRE ATT&CK group data and D3FEND labels, extracted into the console

- **Status:** accepted
- **Date:** 2026-12-11

## Context

Roadmap items 8 and 10 in `docs/research-attack-validation.md` need two MITRE data sets the product did not have:

- **Threat groups (ATT&CK).** Which techniques each group is known to use, with names and tactics, to show how much of a group's technique list the catalog can test and what the twins showed.
- **D3FEND.** A defensive-technique label for each control and fix ("Implements D3FEND X, which counters ATT&CK Y").

Both are large upstream files (ATT&CK Enterprise is 55 MB of STIX; the D3FEND ontology is 4.8 MB of JSON-LD) that change with each release. They are downloaded data, so nothing in them may run, and the attack catalog's rule applies: what the product shows is pinned, hashed and changed only by a reviewed commit (§6.4 invariant 7 is about the catalog; the same discipline keeps these labels honest).

## Decision

**Pin, extract, commit the extract.** Two scripts in `scripts/attack-data/` read the downloaded files as JSON only (run with `python -I`, paths passed as arguments, the download kept in its own empty directory) and write small files the console imports:

| File | From | Pin |
| --- | --- | --- |
| `apps/web/lib/data/attack-groups.json` (~170 KB: 178 groups, 539 techniques, 4,815 group-uses-technique links) | `enterprise-attack/enterprise-attack.json` of [mitre-attack/attack-stix-data](https://github.com/mitre-attack/attack-stix-data) | ATT&CK **20.1**, tag `v20.1`, commit `f59b03ecf828579d5f9e93683ce25b7e2e5fd9d7`, file SHA-256 `539a843a7b53ed9749740b2123dddae3726b1a4831841c32aca740b011b910b5` |
| `apps/web/lib/data/d3fend.json` (44 controls, 25 D3FEND techniques) | `https://d3fend.mitre.org/ontologies/d3fend.json` and D3FEND's per-technique ATT&CK mappings (`/api/offensive-technique/attack/<ID>.json`) | D3FEND **1.6.0** (released 2026-08-31), ontology file SHA-256 `e1546d432c6aa64d45b62dd9e9484b0774ae84de7ff3605ff9dd4e20278957bf` |

Each extract records its source, version and hash in its own header fields. The group file keeps only: group ID, name, aliases, a short description (first sentences, citations stripped), the attack.mitre.org URL and the techniques the group uses directly; tactics in matrix order; and a name and tactics for each technique used. Group-to-technique links are MITRE's direct "uses" relationships, not ones inherited through software or campaigns.

**D3FEND labels are CyberDitto's review, checked against D3FEND.** Which D3FEND technique a control implements is a judgement, so it lives in the script (`CURATION`, one line of reasoning per control) where a reviewer sees it. The script fails if a chosen ID is not in the pinned ontology or if the curation and the control catalog differ. "Counters ATT&CK Y" is shown only where D3FEND's own ATT&CK mapping links the chosen technique (or a parent D3FEND technique) to one of the control's ATT&CK techniques; elsewhere the label says only what the control implements. A Go test (`compliance/d3fend_labels_test.go`) fails when a control is added, removed or relinked without re-running the script.

**Rendering.** The console imports the extracts statically; there is no API endpoint and no runtime download. The group file loads only on the Threat groups page.

**Wording.** Group coverage is labelled everywhere as *technique overlap, not an emulation of the group*: atomic tests are generic implementations, not the group's tools. "Run the tests for this group's techniques" only preselects catalog tests on Attack & verify; an approver still starts the run, within the per-run limits.

## Updating

1. Download the new release into a new empty scratch directory (never into the repo).
2. Run both scripts (commands in their docstrings) with the new tag, commit and paths.
3. Review the diff of the two JSON files (one group or control per line), update the pins in this ADR and `THIRD_PARTY_NOTICES.md`, and run `go test ./internal/domain/compliance/` and the web smoke tests.

## Consequences

- No network access at build or run time; the console shows exactly what was reviewed.
- The data ages until someone moves the pin. The pinned version is shown under the Threat groups view.
- ATT&CK 20.1 retired T1562.001, T1562.004 and T1562.010 (now T1685, T1686, T1689). Three controls still link the old IDs; the D3FEND file names them as retired. Relinking those controls is a separate change to the control catalog.

## Alternatives considered

- **Serve the data from the API.** Adds endpoints, fixtures and handlers for static reference data with no workspace content; rejected for now. Moving it later (for example for the Copilot) only changes where the same file is read.
- **Fetch from MITRE at runtime.** Unpinned, needs egress, and the shown data could change without review. Rejected.
- **Commit the full upstream files.** 60 MB of mostly unused data. Rejected.
- **Derive D3FEND labels purely from D3FEND's inferred mapping.** That mapping lists many techniques per ATT&CK ID (file analysis, decoys, restore, …), most of which a given setting does not implement. Rejected in favour of a reviewed choice checked against it.
