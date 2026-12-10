# Third-party notices

## templUI (shadcn-templ)

The list-table visual conventions in `shell/styles.templ` (the 2.5rem header
height, the cell padding, the row hover and selected pattern, the caption, the
footer, the horizontal-scroll wrapper, the `data-slot` hooks) were ported from
templUI's `components/table` and the `cn-table-*` rules of its style sheets,
compiled by hand from Tailwind utilities into plain CSS over go-panel's own
tokens. No templUI code or dependency is shipped.

Source: https://github.com/templui/templui (formerly axadrn/shadcn-templ)

```
MIT License

Copyright (c) 2023 Axel Adrian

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
```
