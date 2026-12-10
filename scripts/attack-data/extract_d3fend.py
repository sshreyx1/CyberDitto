"""Build the pinned D3FEND labels for CyberDitto's controls and fixes.

Each control (and the reviewed fix template that shares its ID) is labelled with the
MITRE D3FEND defensive technique(s) it implements. The choice is CyberDitto's own and
is reviewed here, in CURATION. The script checks every chosen ID exists in the pinned
D3FEND ontology, takes names and tactics from it, and records, for each ATT&CK technique
the control is linked to, which chosen D3FEND techniques D3FEND's own ATT&CK mapping
links to it (directly or through a parent D3FEND technique). The console only says
"counters ATT&CK Y" where D3FEND's mapping agrees.

Inputs are downloaded data, parsed as JSON only. Run with the isolated interpreter:

    python -I scripts/attack-data/extract_d3fend.py <dir> --controls services/api/internal/domain/compliance \
        --attack <enterprise-attack.json> --attack-version 20.1 --out apps/web/lib/data/d3fend.json

<dir> holds d3fend.json (https://d3fend.mitre.org/ontologies/d3fend.json), version.json
(https://d3fend.mitre.org/api/version.json) and attack/<ID>.json for each ATT&CK
technique the controls name (https://d3fend.mitre.org/api/offensive-technique/attack/<ID>.json).

See docs/adr/0024-pinned-attack-and-d3fend-data.md.
"""

import argparse
import hashlib
import json
import os
import re

# control ID -> (D3FEND technique IDs it implements, why, in one line)
CURATION = {
    "CD-FW-001": (["D3-ITF"], "The firewall filters inbound traffic on every network profile."),
    "CD-FW-002": (["D3-ITF"], "Unsolicited inbound connections are dropped by default."),
    "CD-AV-001": (["D3-FA"], "Real-time protection analyses files as they are written and run."),
    "CD-AV-002": (["D3-FCR"], "Fresh signatures are the content rules file analysis matches against."),
    "CD-AV-003": (["D3-PA", "D3-FA"], "Behaviour monitoring analyses processes; script and download scanning analyse content."),
    "CD-UAC-001": (["D3-UAP"], "Administrators run with a standard token until they elevate."),
    "CD-UAC-002": (["D3-UAP"], "Elevation to full administrator rights needs consent."),
    "CD-UAC-003": (["D3-UAP"], "Local administrators get a filtered token over the network."),
    "CD-LSA-001": (["D3-KBPI"], "The kernel isolates LSASS as a protected process."),
    "CD-LSA-002": (["D3-CH"], "Weak LAN Manager hashes are never stored."),
    "CD-LSA-003": (["D3-CH"], "Only NTLMv2 responses are sent; weaker ones are refused."),
    "CD-LSA-004": (["D3-UAP"], "Anonymous sessions can't list accounts and shares."),
    "CD-VBS-001": (["D3-HBPI"], "Secrets move into a virtualisation-isolated process."),
    "CD-VBS-002": (["D3-HBPI", "D3-DLIC"], "Kernel code integrity is enforced from an isolated environment."),
    "CD-RDP-001": (["D3-DRA"], "Remote Desktop is off, or needs authentication before a session starts."),
    "CD-SMB-001": (["D3-ACH"], "The obsolete SMBv1 protocol is removed."),
    "CD-SMB-002": (["D3-MAN"], "SMB messages to this machine must be signed."),
    "CD-SMB-003": (["D3-MAN"], "SMB messages from this machine must be signed."),
    "CD-LOG-001": (["D3-SEA"], "PowerShell script blocks are recorded for analysis."),
    "CD-ACC-001": (["D3-AL"], "The Guest account is disabled."),
    "CD-ACC-002": (["D3-AL"], "The well-known built-in Administrator account is disabled."),
    "CD-ACC-003": (["D3-SPP"], "Every enabled local account must have a password."),
    "CD-ACC-004": (["D3-UAP"], "Few accounts hold local administrator rights."),
    "CD-UPD-001": (["D3-SU"], "Security updates are installed regularly."),
    "CD-BOOT-001": (["D3-BA"], "The firmware only starts signed boot loaders."),
    "CD-BOOT-002": (["D3-TBI"], "A TPM measures the boot chain."),
    "CD-DISK-001": (["D3-DENCR"], "The system volume is encrypted at rest."),
    "CD-WINRM-001": (["D3-MENCR", "D3-CTS"], "WinRM refuses unencrypted traffic and clear-text Basic credentials."),
    "CD-AUTO-001": (["D3-PH"], "Inserted media can't start programs on its own."),
    "CD-NET-001": (["D3-DRA"], "Legacy clear-text remote-access services are not listening."),
    "CD-AUD-001": (["D3-PSA"], "Every new process is recorded for analysis."),
    "CD-AUD-002": (["D3-PSA"], "Process events carry the full command line for analysis."),
    "CD-ASR-001": (["D3-SCF"], "Defender filters attempts to open LSASS for reading."),
    "CD-ASR-002": (["D3-PSA"], "Defender blocks processes spawned through PsExec or WMI."),
    "CD-ASR-003": (["D3-SCP"], "Defender stops new WMI event subscriptions being created for persistence."),
    "CD-ASR-004": (["D3-SEA"], "Defender analyses scripts and blocks likely obfuscated ones."),
    "CD-ASR-005": (["D3-DLIC"], "Defender blocks known-vulnerable signed drivers."),
    "CD-ASR-006": (["D3-PSA"], "Defender blocks scripts from starting downloaded programs."),
    "CD-ASR-007": (["D3-FA"], "Defender recognises copied or renamed system binaries."),
    "CD-WDIG-001": (["D3-CH"], "Sign-in passwords are not kept in memory in clear text."),
    "CD-LLMNR-001": (["D3-PH"], "The spoofable multicast name-resolution protocol is off."),
    "CD-PSV-001": (["D3-PH"], "The PowerShell 2.0 engine, which has no script logging, is removed."),
    "CD-PWD-001": (["D3-SPP"], "Local passwords have a minimum length."),
    "CD-LOCK-001": (["D3-AL"], "Accounts lock after repeated wrong passwords."),
}

ID_RE = re.compile(r'ID:\s*"(CD-[A-Z0-9-]+)"')
TECH_RE = re.compile(r"Techniques:\s*\[\]string\{([^}]*)\}")


def controls_from_go(folder):
    out = {}
    for name in sorted(os.listdir(folder)):
        if not name.startswith("controls") or not name.endswith(".go") or name.endswith("_test.go"):
            continue
        src = open(os.path.join(folder, name), encoding="utf-8").read()
        ids = ID_RE.findall(src)
        techs = TECH_RE.findall(src)
        if len(ids) != len(techs):
            raise SystemExit(f"{name}: {len(ids)} IDs but {len(techs)} technique lists")
        for i, t in zip(ids, techs):
            out[i] = re.findall(r'"(T[0-9.]+)"', t)
    return out


def as_list(v):
    if v is None:
        return []
    return v if isinstance(v, list) else [v]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("dir")
    ap.add_argument("--controls", required=True)
    ap.add_argument("--attack", required=True, help="the pinned enterprise-attack.json, for technique names")
    ap.add_argument("--attack-version", required=True)
    ap.add_argument("--out", required=True)
    a = ap.parse_args()

    raw = open(os.path.join(a.dir, "d3fend.json"), "rb").read()
    version = json.load(open(os.path.join(a.dir, "version.json"), encoding="utf-8"))
    graph = json.loads(raw.decode("utf-8"))["@graph"]
    nodes = {n["@id"]: n for n in graph}
    by_d3 = {n["d3f:d3fend-id"]: n for n in graph if str(n.get("d3f:d3fend-id", "")).startswith("D3-")}

    def tactic(node, seen=()):
        for e in as_list(node.get("d3f:enables")):
            t = nodes.get(e["@id"])
            if t:
                return t.get("rdfs:label")
        for p in as_list(node.get("rdfs:subClassOf")):
            pid = p.get("@id") if isinstance(p, dict) else None
            if pid and pid in nodes and pid not in seen:
                r = tactic(nodes[pid], seen + (pid,))
                if r:
                    return r
        return None

    def ancestors(node):
        """D3FEND IDs of the node and every parent technique."""
        out, stack, seen = [], [node], set()
        while stack:
            n = stack.pop()
            if n["@id"] in seen:
                continue
            seen.add(n["@id"])
            if str(n.get("d3f:d3fend-id", "")).startswith("D3-"):
                out.append(n["d3f:d3fend-id"])
            for p in as_list(n.get("rdfs:subClassOf")):
                pid = p.get("@id") if isinstance(p, dict) else None
                if pid in nodes:
                    stack.append(nodes[pid])
        return out

    controls = controls_from_go(a.controls)
    if set(controls) != set(CURATION):
        raise SystemExit(f"curation out of step with controls: missing {sorted(set(controls) - set(CURATION))}, extra {sorted(set(CURATION) - set(controls))}")

    mapped = {}
    for t in sorted({t for ts in controls.values() for t in ts}):
        p = os.path.join(a.dir, "attack", f"{t}.json")
        d = json.load(open(p, encoding="utf-8"))
        mapped[t] = {b["def_tech_id"]["value"] for b in d["off_to_def"]["results"]["bindings"] if "def_tech_id" in b}

    # ATT&CK names for the controls' techniques, "Parent: Sub" for sub-techniques.
    # An ID the pinned release has retired keeps its old name and says what replaced it.
    objs = json.load(open(a.attack, encoding="utf-8"))["objects"]
    by_ref = {o["id"]: o for o in objs}
    revoked_by = {o["source_ref"]: o["target_ref"] for o in objs if o["type"] == "relationship" and o.get("relationship_type") == "revoked-by"}

    def ext_id(o):
        ref = next((r for r in o.get("external_references", []) if r.get("source_name") == "mitre-attack"), None)
        return ref["external_id"] if ref else None

    names, retired = {}, {}
    for o in objs:
        if o["type"] != "attack-pattern" or not ext_id(o):
            continue
        if o.get("revoked") or o.get("x_mitre_deprecated"):
            tgt = by_ref.get(revoked_by.get(o["id"], ""))
            retired[ext_id(o)] = (o["name"], ext_id(tgt) if tgt else None)
        else:
            names[ext_id(o)] = o["name"]
    attack_names = {}
    for t in sorted({t for ts in controls.values() for t in ts}):
        parent = t.split(".")[0]
        if t in names:
            attack_names[t] = f"{names[parent]}: {names[t]}" if "." in t else names[t]
        elif t in retired:
            name, now = retired[t]
            attack_names[t] = f"{name} (retired in ATT&CK {a.attack_version}{f'; now {now}' if now else ''})"
            print(f"note: {t} is retired in this ATT&CK release{f', replaced by {now}' if now else ''}")
        else:
            raise SystemExit(f"{t} is not in the ATT&CK bundle")

    techniques = {}
    out_controls = {}
    for cid in sorted(CURATION):
        ids, why = CURATION[cid]
        counters = {}
        for d3 in ids:
            n = by_d3.get(d3)
            if not n:
                raise SystemExit(f"{cid}: {d3} is not in D3FEND {version['version']}")
            techniques[d3] = {
                "name": n["rdfs:label"],
                "tactic": tactic(n),
                "url": f"https://d3fend.mitre.org/technique/{n['@id']}/",
            }
            lineage = ancestors(n)
            for t in controls[cid]:
                if mapped[t] & set(lineage):
                    counters.setdefault(t, []).append(d3)
        out_controls[cid] = {"d3fend": ids, "why": why, "attack": controls[cid], "counters": counters}

    out = {
        "d3fend_version": version["version"],
        "release_date": version["release_date"],
        "ontology_url": "https://d3fend.mitre.org/ontologies/d3fend.json",
        "ontology_sha256": hashlib.sha256(raw).hexdigest(),
        "published_ontology_hash_sha256": version.get("ontology_hash_sha256"),
        "mapping_api": "https://d3fend.mitre.org/api/offensive-technique/attack/{id}.json",
        "license": "MIT, Copyright (c) 2022 The MITRE Corporation (github.com/d3fend/d3fend-ontology)",
        "note": "Control-to-D3FEND labels are CyberDitto's own review; 'counters' lists only pairs D3FEND's ATT&CK mapping also links.",
        "attack_version": a.attack_version,
        "techniques": dict(sorted(techniques.items())),
        "attack_names": attack_names,
        "controls": out_controls,
    }
    lines = ["{"]
    head = [k for k in out if k not in ("techniques", "attack_names", "controls")]
    for k in head:
        lines.append(f"  {json.dumps(k)}: {json.dumps(out[k], ensure_ascii=False)},")
    for section in ("techniques", "attack_names", "controls"):
        lines.append(f'  "{section}": {{')
        items = list(out[section].items())
        for i, (k, v) in enumerate(items):
            lines.append(f"    {json.dumps(k)}: {json.dumps(v, ensure_ascii=False)}" + ("," if i < len(items) - 1 else ""))
        lines.append("  }" + ("," if section != "controls" else ""))
    lines.append("}")
    with open(a.out, "w", encoding="utf-8", newline="") as f:
        f.write("\r\n".join(lines) + "\r\n")
    agreed = sum(1 for c in out_controls.values() if c["counters"])
    print(f"D3FEND {out['d3fend_version']} sha256={out['ontology_sha256']}: {len(out_controls)} controls, {len(techniques)} techniques, {agreed} with a D3FEND-agreed counter")


if __name__ == "__main__":
    main()
