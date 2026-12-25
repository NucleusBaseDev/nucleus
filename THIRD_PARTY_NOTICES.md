# Third-party notices

Nucleus is licensed under the [Apache License 2.0](LICENSE). The material
below was copied into this repository from other projects and keeps its own
licence.

The Go modules and npm packages that the build puts in the binary aren't
copied here. Their licences and notices are in
`web/public/third-party-licences.txt`, which is generated and is part of every
binary: `nucleus licences` prints it (README, "Dependency licences").

## BMad Method

The `bmad*` and `bmod*` skills in `.agents/skills/` and `.claude/skills/`, and
the files installed with them in `_bmad/`, come from
[bmad-code-org/BMAD-METHOD](https://github.com/bmad-code-org/BMAD-METHOD), at
the commit in [`skills-lock.json`](skills-lock.json). The `nucleus-*` skills
are part of Nucleus.

BMad, BMad Method and BMad Core are trademarks of BMad Code, LLC. Nucleus is
not made or endorsed by BMad Code, LLC. The
[contributors](https://github.com/bmad-code-org/BMAD-METHOD/blob/main/CONTRIBUTORS.md)
and [trademark guidelines](https://github.com/bmad-code-org/BMAD-METHOD/blob/main/TRADEMARK.md)
named in the licence are in that project.

```text
MIT License

Copyright (c) 2025 BMad Code, LLC

This project incorporates contributions from the open source community.
See [CONTRIBUTORS.md](CONTRIBUTORS.md) for contributor attribution.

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

TRADEMARK NOTICE:
BMad™, BMad Method™, and BMad Core™ are trademarks of BMad Code, LLC, covering all
casings and variations (including BMAD, bmad, BMadMethod, BMAD-METHOD, etc.). The use of
these trademarks in this software does not grant any rights to use the trademarks
for any other purpose. See [TRADEMARK.md](TRADEMARK.md) for detailed guidelines.
```

## Fonts

The Nucleus wordmark is drawn from Inter outlines, and the web app serves
Inter, Source Sans 3 and IBM Plex Mono. Each is under the SIL Open Font
License 1.1:

- Inter: [`web/public/inter-OFL.txt`](web/public/inter-OFL.txt)
- Source Sans 3: [`web/public/source-sans-3-OFL.txt`](web/public/source-sans-3-OFL.txt)
- IBM Plex Mono: [`web/public/ibm-plex-mono-OFL.txt`](web/public/ibm-plex-mono-OFL.txt)
