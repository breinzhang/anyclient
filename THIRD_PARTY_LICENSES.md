# Third-party licenses

LocalDevTool is licensed under the [Apache License 2.0](LICENSE). The items
below are distributed with it and keep their own licenses.

## Wails v3 project template

The build scaffolding under `build/` and the Taskfiles (`Taskfile.yml`,
`build/**/Taskfile.yml`) originate from the
[Wails](https://github.com/wailsapp/wails) v3 project template.

Copyright (c) 2018 Lea Anthony

MIT License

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

## Geist

The Geist Sans and Geist Mono variable fonts bundled at
`frontend/src/assets/fonts/` (from the npm package `geist` 1.9.2) are licensed
under the SIL Open Font License 1.1; the full text is in
`frontend/src/assets/fonts/OFL.txt`.

Copyright (c) 2023 Vercel, in collaboration with basement.studio

## Reicon

The icons used by the interface come from the `reicon-vue` npm package
(https://reicon.dev). MIT License:

Copyright (c) 2025 REICON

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

## Dependencies

The Go modules listed in `go.mod` and the npm packages listed in
`frontend/package.json` are covered by their own licenses. Go module license
texts are in the module cache (`go mod download -json <module>` prints each
module's directory); npm license information is in each package's
`package.json`.
