# Third-Party Notices

## Defuddle rule data and adapted rule logic

- Source: https://github.com/kepano/defuddle
- Version: v0.19.13
- Commit: `aabdc3156a69a45a14fce20b9e4d6c6f571dfb0d`
- License: MIT (Copyright (c) 2025 Steph Ango (@kepano))

Files adapted from Defuddle:

- `parse/rules_data.go` — generated from `src/constants.ts` (exact selectors, partial-match tokens, hidden selectors, footnote list selectors, inline element list, test attributes, responsive show pattern).
- `parse/rules_selectors.go` — adapted from `src/removals/selectors.ts`, `src/removals/hidden.ts`, `src/utils/dom.ts`, and `src/constants.ts`.
- `parse/rules_content.go` — adapted from `src/removals/content-patterns.ts`, `src/content-boundary.ts`, `src/elements/headings.ts`, and the trailing-heading cleanup in `src/standardize.ts`.

MIT License

Copyright (c) 2025 Steph Ango (@kepano)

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
