# Third-party notices

CyberDitto's own code is all rights reserved (see `LICENSE`). It includes or derives content from the following third-party works, under their own licences.

## Atomic Red Team

`services/api/internal/adapters/atomic/catalog.json` contains a curated subset of test definitions from [Atomic Red Team](https://github.com/redcanaryco/atomic-red-team), pinned to commit `a0e3f9bc69fed2fd711bd1f1aa87a40c33482fe6`, reformatted by `services/api/cmd/catalog-import`.

    
    The MIT License
    
    Copyright (c) 2018 Red Canary, Inc.
    
    Permission is hereby granted, free of charge, to any person obtaining a copy
    of this software and associated documentation files (the "Software"), to deal
    in the Software without restriction, including without limitation the rights
    to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
    copies of the Software, and to permit persons to whom the Software is
    furnished to do so, subject to the following conditions:
    
    The above copyright notice and this permission notice shall be included in
    all copies or substantial portions of the Software.
    
    THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
    IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
    FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
    AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
    LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
    OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
    THE SOFTWARE.

## MITRE ATT&CK

`apps/web/lib/data/attack-groups.json` contains group names, aliases, shortened descriptions, URLs, tactic and technique names and group-to-technique relationships extracted from MITRE ATT&CK® Enterprise v20.1 ([mitre-attack/attack-stix-data](https://github.com/mitre-attack/attack-stix-data), tag `v20.1`, commit `f59b03ecf828579d5f9e93683ce25b7e2e5fd9d7`, `enterprise-attack/enterprise-attack.json` SHA-256 `539a843a7b53ed9749740b2123dddae3726b1a4831841c32aca740b011b910b5`) by `scripts/attack-data/extract_attack_groups.py`. `apps/web/lib/data/d3fend.json` and `apps/web/lib/attack.ts` also reproduce ATT&CK technique IDs, tactic membership and names.

    © 2026 The MITRE Corporation. This work is reproduced and distributed with
    the permission of The MITRE Corporation.

    LICENSE

    The MITRE Corporation (MITRE) hereby grants you a non-exclusive,
    royalty-free license to use ATT&CK® for research, development, and
    commercial purposes. Any copy you make for such purposes is authorized
    provided that you reproduce MITRE's copyright designation and this license
    in any such copy.

    DISCLAIMERS

    MITRE does not claim ATT&CK enumerates all possibilities for the types of
    actions and behaviors documented as part of its adversary model and
    framework of techniques. Using the information contained within ATT&CK to
    address or cover full categories of techniques will not guarantee full
    defensive coverage as there may be undisclosed techniques or variations on
    existing techniques not documented by ATT&CK.

    ALL DOCUMENTS AND THE INFORMATION CONTAINED THEREIN ARE PROVIDED ON AN "AS
    IS" BASIS AND THE CONTRIBUTOR, THE ORGANIZATION HE/SHE REPRESENTS OR IS
    SPONSORED BY (IF ANY), THE MITRE CORPORATION, ITS BOARD OF TRUSTEES,
    OFFICERS, AGENTS, AND EMPLOYEES, DISCLAIM ALL WARRANTIES, EXPRESS OR
    IMPLIED, INCLUDING BUT NOT LIMITED TO ANY WARRANTY THAT THE USE OF THE
    INFORMATION THEREIN WILL NOT INFRINGE ANY RIGHTS OR ANY IMPLIED WARRANTIES
    OF MERCHANTABILITY OR FITNESS FOR A PARTICULAR PURPOSE.

MITRE ATT&CK and ATT&CK are registered trademarks of The MITRE Corporation. Terms of use: https://attack.mitre.org/resources/legal-and-branding/terms-of-use/

## MITRE D3FEND

`apps/web/lib/data/d3fend.json` contains D3FEND technique IDs, names, tactics and URLs, and pairs from D3FEND's ATT&CK mapping, taken from the D3FEND ontology 1.6.0 (`https://d3fend.mitre.org/ontologies/d3fend.json`, SHA-256 `e1546d432c6aa64d45b62dd9e9484b0774ae84de7ff3605ff9dd4e20278957bf`) and D3FEND's mapping API by `scripts/attack-data/extract_d3fend.py`. Which D3FEND technique each CyberDitto control implements is CyberDitto's own labelling, not MITRE's.

    MIT License

    Copyright (c) 2022 The MITRE Corporation

    Permission is hereby granted, free of charge, to any person obtaining a copy
    of this software and associated documentation files (the "Software"), to deal
    in the Software without restriction, including without limitation the rights
    to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
    copies of the Software, and to permit persons to whom the Software is
    furnished to do so, subject to the following conditions:

    The above copyright notice and this permission notice shall be included in all
    copies or substantial portions of the Software.

    THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
    IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
    FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
    AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
    LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
    OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
    SOFTWARE.
## SigmaHQ detection rules

`services/api/internal/domain/sigma/sigmahq/rules.json` contains, verbatim, the Windows process-creation, PowerShell script-block and Microsoft Defender rules from the `sigma_core+.zip` asset of [SigmaHQ/sigma](https://github.com/SigmaHQ/sigma) release `r2026-07-01` (commit `552f3fee420ef232a8e5790c4fae591847e32347`, zip SHA-256 `188b56f8f4bf69b26c0201b4f192edbe8fef165c38b7ff9a9eafc3fe4f5f72ae`), extracted by `services/api/cmd/sigma-import`. Each rule keeps its `author` field, and every match CyberDitto shows names the rule's author and links to the rule at that commit (`docs/adr/0025-sigma-detection-rules.md`). The rules are licensed under the Detection Rule License 1.1 (https://github.com/SigmaHQ/Detection-Rule-License):

    # Detection Rule License (DRL) 1.1
    
    Permission is hereby granted, free of charge, to any person obtaining a copy of this rule set and associated documentation files (the "Rules"), to deal in the Rules without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Rules, and to permit persons to whom the Rules are furnished to do so, subject to the following conditions:
    
    If you share the Rules (including in modified form), you must retain the following if it is supplied within the Rules:
    
    1. identification of the authors(s) ("author" field) of the Rule and any others designated to receive attribution, in any reasonable manner requested by the Rule author (including by pseudonym if designated).
    
    2. a URI or hyperlink to the Rule set or explicit Rule to the extent reasonably practicable
    
    3. indicate the Rules are licensed under this Detection Rule License, and include the text of, or the URI or hyperlink to, this Detection Rule License to the extent reasonably practicable
    
    If you use the Rules (including in modified form) on data, messages based on matches with the Rules must retain the following if it is supplied within the Rules:
    
    1. identification of the authors(s) ("author" field) of the Rule and any others designated to receive attribution, in any reasonable manner requested by the Rule author (including by pseudonym if designated).
    
    THE RULES ARE PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE RULES OR THE USE OR OTHER DEALINGS IN THE RULES.
