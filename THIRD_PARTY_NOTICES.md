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

## SigmaHQ detection rules

`services/api/internal/domain/sigma/sigmahq/rules.json` contains, verbatim, the Windows process-creation, PowerShell script-block and Microsoft Defender rules from the `sigma_core+.zip` asset of [SigmaHQ/sigma](https://github.com/SigmaHQ/sigma) release `r2026-07-01` (commit `552f3fee420ef232a8e5790c4fae591847e32347`, zip SHA-256 `188b56f8f4bf69b26c0201b4f192edbe8fef165c38b7ff9a9eafc3fe4f5f72ae`), extracted by `services/api/cmd/sigma-import`. Each rule keeps its `author` field, and every match CyberDitto shows names the rule's author and links to the rule at that commit (`docs/adr/0024-sigma-detection-rules.md`). The rules are licensed under the Detection Rule License 1.1 (https://github.com/SigmaHQ/Detection-Rule-License):

    # Detection Rule License (DRL) 1.1
    
    Permission is hereby granted, free of charge, to any person obtaining a copy of this rule set and associated documentation files (the "Rules"), to deal in the Rules without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Rules, and to permit persons to whom the Rules are furnished to do so, subject to the following conditions:
    
    If you share the Rules (including in modified form), you must retain the following if it is supplied within the Rules:
    
    1. identification of the authors(s) ("author" field) of the Rule and any others designated to receive attribution, in any reasonable manner requested by the Rule author (including by pseudonym if designated).
    
    2. a URI or hyperlink to the Rule set or explicit Rule to the extent reasonably practicable
    
    3. indicate the Rules are licensed under this Detection Rule License, and include the text of, or the URI or hyperlink to, this Detection Rule License to the extent reasonably practicable
    
    If you use the Rules (including in modified form) on data, messages based on matches with the Rules must retain the following if it is supplied within the Rules:
    
    1. identification of the authors(s) ("author" field) of the Rule and any others designated to receive attribution, in any reasonable manner requested by the Rule author (including by pseudonym if designated).
    
    THE RULES ARE PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE RULES OR THE USE OR OTHER DEALINGS IN THE RULES.
