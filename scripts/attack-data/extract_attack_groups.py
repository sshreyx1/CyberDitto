"""Extract the pinned ATT&CK threat-group data the console's Threat groups view uses.

Reads MITRE's enterprise-attack.json (STIX 2.1, from github.com/mitre-attack/attack-stix-data)
and writes apps/web/lib/data/attack-groups.json: the tactics in matrix order, every
technique a group uses (name and tactics), and each group's ID, name, aliases, a short
description, its attack.mitre.org URL and the techniques it uses. Nothing else is kept.

The input is downloaded data: this script only parses it as JSON and never executes
anything from it. Run it with the isolated interpreter and pass paths as arguments:

    python -I scripts/attack-data/extract_attack_groups.py <enterprise-attack.json> \
        --tag v20.1 --commit <sha> --catalog services/api/internal/adapters/atomic/catalog.json \
        --out apps/web/lib/data/attack-groups.json

See docs/adr/0024-pinned-attack-and-d3fend-data.md.
"""

import argparse
import hashlib
import json
import re

CITATION = re.compile(r"\(Citation:[^)]*\)")
MD_LINK = re.compile(r"\[([^\]]+)\]\([^)]*\)")
HTML_TAG = re.compile(r"<[^>]+>")
SPACES = re.compile(r"\s+")
MAX_SUMMARY = 320


def live(o):
    return not o.get("revoked") and not o.get("x_mitre_deprecated")


def attack_id(o):
    for r in o.get("external_references", []):
        if r.get("source_name") == "mitre-attack":
            return r.get("external_id"), r.get("url")
    return None, None


def summary(text):
    """First sentences of a description, citations and markup removed, up to MAX_SUMMARY chars."""
    t = CITATION.sub("", text or "")
    t = MD_LINK.sub(r"\1", t)
    t = HTML_TAG.sub("", t)
    t = SPACES.sub(" ", t).strip()
    out = ""
    for s in re.split(r"(?<=[.!?])\s+(?=[A-Z])", t):
        nxt = (out + " " + s).strip()
        if out and len(nxt) > MAX_SUMMARY:
            break
        out = nxt
    if len(out) > MAX_SUMMARY:
        out = out[: MAX_SUMMARY - 1].rsplit(" ", 1)[0] + "…"
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("bundle")
    ap.add_argument("--tag", required=True)
    ap.add_argument("--commit", required=True)
    ap.add_argument("--catalog", required=True)
    ap.add_argument("--out", required=True)
    a = ap.parse_args()

    raw = open(a.bundle, "rb").read()
    sha = hashlib.sha256(raw).hexdigest()
    objs = json.loads(raw.decode("utf-8"))["objects"]
    by_ref = {o["id"]: o for o in objs}

    collection = next(o for o in objs if o["type"] == "x-mitre-collection")
    marking = next(o for o in objs if o["type"] == "marking-definition")
    matrix = next(o for o in objs if o["type"] == "x-mitre-matrix" and live(o))
    tactics = []
    for ref in matrix["tactic_refs"]:
        t = by_ref[ref]
        tid, _ = attack_id(t)
        tactics.append({"id": tid, "shortname": t["x_mitre_shortname"], "name": t["name"]})

    techniques = {}
    for o in objs:
        if o["type"] == "attack-pattern" and live(o):
            tid, _ = attack_id(o)
            phases = [p["phase_name"] for p in o.get("kill_chain_phases", []) if p.get("kill_chain_name") == "mitre-attack"]
            techniques[o["id"]] = (tid, o["name"], phases)

    uses = {}
    for o in objs:
        if o["type"] != "relationship" or o.get("relationship_type") != "uses" or not live(o):
            continue
        src, dst = o["source_ref"], o["target_ref"]
        if src.startswith("intrusion-set--") and dst in techniques:
            uses.setdefault(src, set()).add(techniques[dst][0])

    used = set()
    groups = []
    for o in objs:
        if o["type"] != "intrusion-set" or not live(o):
            continue
        gid, url = attack_id(o)
        techs = sorted(uses.get(o["id"], set()))
        used.update(techs)
        aliases = [x for x in o.get("aliases", []) if x != o["name"]]
        groups.append({"id": gid, "name": o["name"], "aliases": aliases, "summary": summary(o.get("description")), "url": url, "techniques": techs})
    groups.sort(key=lambda g: int(g["id"][1:]))

    # Parents of used sub-techniques too, so the matrix can name them.
    names = {tid: (name, phases) for tid, name, phases in techniques.values()}
    need = set(used) | {t.split(".")[0] for t in used}
    tech_out = {t: {"name": names[t][0], "tactics": names[t][1]} for t in sorted(need) if t in names}

    catalog = json.load(open(a.catalog, encoding="utf-8"))
    missing = sorted({t["technique_id"] for t in catalog["tests"]} - set(names))
    if missing:
        print("catalog techniques not in this ATT&CK release (shown as unmapped):", " ".join(missing))

    out = {
        "attack_version": collection.get("x_mitre_version"),
        "domain": "enterprise-attack",
        "source": "https://github.com/mitre-attack/attack-stix-data",
        "tag": a.tag,
        "commit": a.commit,
        "file": "enterprise-attack/enterprise-attack.json",
        "sha256": sha,
        "modified": collection.get("modified"),
        "copyright": marking["definition"]["statement"],
        "terms": "https://attack.mitre.org/resources/legal-and-branding/terms-of-use/",
        "note": "Group-to-technique 'uses' relationships as published by MITRE, direct only (not via software or campaigns).",
        "tactics": tactics,
        "techniques": tech_out,
        "groups": groups,
    }
    # One group or technique per line: readable diffs when the pin moves.
    lines = ["{"]
    head = [k for k in out if k not in ("tactics", "techniques", "groups")]
    for k in head:
        lines.append(f"  {json.dumps(k)}: {json.dumps(out[k], ensure_ascii=False)},")
    lines.append(f'  "tactics": {json.dumps(tactics, ensure_ascii=False)},')
    lines.append('  "techniques": {')
    items = list(tech_out.items())
    for i, (k, v) in enumerate(items):
        lines.append(f"    {json.dumps(k)}: {json.dumps(v, ensure_ascii=False)}" + ("," if i < len(items) - 1 else ""))
    lines.append("  },")
    lines.append('  "groups": [')
    for i, g in enumerate(groups):
        lines.append("    " + json.dumps(g, ensure_ascii=False) + ("," if i < len(groups) - 1 else ""))
    lines.append("  ]")
    lines.append("}")
    with open(a.out, "w", encoding="utf-8", newline="") as f:
        f.write("\r\n".join(lines) + "\r\n")
    print(f"ATT&CK {out['attack_version']} sha256={sha}: {len(groups)} groups, {len(tech_out)} techniques, {sum(len(g['techniques']) for g in groups)} uses")


if __name__ == "__main__":
    main()
