# Third-party notices

NotesAnkify is licensed under the GNU Affero General Public License, version 3
or (at your option) any later version. See [LICENSE](LICENSE).

The released NotesAnkify programs include the components below. Each one stays
under its own licence, as published by its authors at the source given. The
list covers the command-line program and the desktop app for macOS, Windows
and Linux.

- "Released" is v0.1.0, v0.1.1 and v1.0.0. All three were built from the same
  module versions.
- "Current" is the `main` branch, the basis of the next release.

Components used only by tests or developer tools (Ginkgo, Gomega, pdfcpu) are
not part of the released programs and are not listed.

## PDF rendering: MuPDF

The PDF engine is MuPDF 1.24.9 by Artifex Software, Inc., statically linked
through go-fitz. MuPDF is licensed under the GNU AGPL, version 3 or later, and
this is why NotesAnkify uses the same licence.

| Component | Version | Licence | Source |
|---|---|---|---|
| go-fitz | v1.24.14 (released and current) | AGPL-3.0 | https://github.com/gen2brain/go-fitz |
| MuPDF | 1.24.9 | AGPL-3.0-or-later | https://github.com/ArtifexSoftware/mupdf |
| extract (part of MuPDF) | as bundled with MuPDF 1.24.9 | AGPL-3.0 | https://github.com/ArtifexSoftware/extract |
| jbig2dec (part of MuPDF) | as bundled with MuPDF 1.24.9 | AGPL-3.0-or-later | https://github.com/ArtifexSoftware/jbig2dec |
| MuJS (part of MuPDF) | as bundled with MuPDF 1.24.9 | ISC | https://github.com/ArtifexSoftware/mujs |
| Little CMS, Artifex fork (part of MuPDF) | as bundled with MuPDF 1.24.9 | MIT | https://github.com/ArtifexSoftware/thirdparty-lcms2 |
| FreeType (part of MuPDF) | as bundled with MuPDF 1.24.9 | FreeType License (FTL), used here instead of the GPL-2.0 option | https://freetype.org |
| HarfBuzz (part of MuPDF) | as bundled with MuPDF 1.24.9 | Old MIT | https://github.com/harfbuzz/harfbuzz |
| OpenJPEG (part of MuPDF) | as bundled with MuPDF 1.24.9 | BSD-2-Clause | https://github.com/uclouvain/openjpeg |
| zlib (part of MuPDF) | as bundled with MuPDF 1.24.9 | zlib | https://zlib.net |
| Independent JPEG Group libjpeg (part of MuPDF) | as bundled with MuPDF 1.24.9 | IJG License | https://www.ijg.org |
| Gumbo HTML parser (part of MuPDF) | as bundled with MuPDF 1.24.9 | Apache-2.0 | https://github.com/google/gumbo-parser |
| URW base 35 fonts: Nimbus, Dingbats and Standard Symbols (embedded in MuPDF) | as bundled with MuPDF 1.24.9 | AGPL-3.0 with a font embedding exception | https://github.com/ArtifexSoftware/urw-base35-fonts |
| Charis SIL font (embedded in MuPDF) | as bundled with MuPDF 1.24.9 | SIL Open Font License 1.1 | https://software.sil.org/charis/ |

This software uses FreeType. Portions of this software are copyright © The
FreeType Project (https://freetype.org). All rights reserved.

This software is based in part on the work of the Independent JPEG Group.

## User interface: Fyne and its dependencies

| Component | Released | Current | Licence | Source |
|---|---|---|---|---|
| Fyne | v2.5.3 | v2.8.1 | BSD-3-Clause | https://github.com/fyne-io/fyne |
| Fyne fonts: Noto Sans | bundled with Fyne | bundled with Fyne | SIL Open Font License 1.1 | https://github.com/fyne-io/fyne |
| Fyne fonts: Inter | bundled with Fyne | bundled with Fyne | SIL Open Font License 1.1 | https://github.com/rsms/inter |
| Fyne fonts: DejaVu Sans Mono (Powerline) | bundled with Fyne | bundled with Fyne | Bitstream Vera Fonts licence, DejaVu changes public domain | https://dejavu-fonts.github.io |
| Fyne fonts: EmojiOne Color | bundled with Fyne | bundled with Fyne | MIT | https://github.com/adobe-fonts/emojione-color |
| fyne.io/systray | v1.11.0 | v1.12.3 (pre-release) | Apache-2.0 | https://github.com/fyne-io/systray |
| fyne-io/image | 2022 snapshot | v0.1.1 | BSD-3-Clause | https://github.com/fyne-io/image |
| fyne-io/oksvg | — | v0.2.0 | BSD-3-Clause | https://github.com/fyne-io/oksvg |
| FyshOS/fancyfs | — | v0.0.1 | BSD-3-Clause | https://github.com/FyshOS/fancyfs |
| go-gl/glfw (Go binding) | v3.3 snapshot | v3.4 snapshot | BSD-3-Clause | https://github.com/go-gl/glfw |
| GLFW (C library, bundled in go-gl/glfw) | 3.3 | 3.4 | zlib | https://www.glfw.org |
| go-gl/gl | 2021 snapshot | 2026 snapshot | MIT | https://github.com/go-gl/gl |
| go-text/typesetting | v0.2.0 | v0.3.4 | Unlicense or BSD-3-Clause | https://github.com/go-text/typesetting |
| go-text/render | v0.2.0 | v0.2.1 | Unlicense or BSD-3-Clause | https://github.com/go-text/render |
| godbus/dbus | v5.1.0 | v5.2.2 | BSD-2-Clause | https://github.com/godbus/dbus |
| rymdport/portal (Linux only) | v0.3.0 | v0.4.2 | Apache-2.0 | https://github.com/rymdport/portal |
| fsnotify | v1.7.0 | v1.9.0 | BSD-3-Clause | https://github.com/fsnotify/fsnotify |
| srwiley/oksvg | 2022 snapshot | 2022 snapshot | BSD-3-Clause | https://github.com/srwiley/oksvg |
| srwiley/rasterx | 2022 snapshot | 2022 snapshot | BSD-3-Clause | https://github.com/srwiley/rasterx |
| yuin/goldmark | v1.7.1 | v1.8.2 | MIT | https://github.com/yuin/goldmark |
| nicksnyder/go-i18n | v2.4.0 | v2.5.1 | MIT | https://github.com/nicksnyder/go-i18n |
| BurntSushi/toml | v1.4.0 | v1.6.0 | MIT | https://github.com/BurntSushi/toml |
| jeandeaual/go-locale | 2024 snapshot | 2025 snapshot | MIT | https://github.com/jeandeaual/go-locale |
| jsummers/gobmp | 2015 snapshot | 2023 snapshot | MIT | https://github.com/jsummers/gobmp |
| fredbi/uri | v1.1.0 | — | MIT | https://github.com/fredbi/uri |
| anthonynsimon/bild | — | v0.14.0 | MIT | https://github.com/anthonynsimon/bild |
| clipperhouse/uax29 | — | v2.2.0 | MIT | https://github.com/clipperhouse/uax29 |
| mattn/go-runewidth | — | v0.0.24 | MIT | https://github.com/mattn/go-runewidth |
| nfnt/resize | — | 2018 snapshot | ISC | https://github.com/nfnt/resize |

## Go and other libraries

| Component | Released | Current | Licence | Source |
|---|---|---|---|---|
| Go standard library and runtime | Go 1.23.2 | toolchain used for the build | BSD-3-Clause | https://go.dev |
| golang.org/x/image | v0.21.0 | v0.24.0 | BSD-3-Clause | https://go.googlesource.com/image |
| golang.org/x/net | v0.30.0 | v0.35.0 | BSD-3-Clause | https://go.googlesource.com/net |
| golang.org/x/sys | v0.26.0 | v0.30.0 | BSD-3-Clause | https://go.googlesource.com/sys |
| golang.org/x/text | v0.19.0 | v0.22.0 | BSD-3-Clause | https://go.googlesource.com/text |
| gopkg.in/yaml.v3 (command-line program) | — | v3.0.1 | MIT and Apache-2.0 | https://github.com/go-yaml/yaml |

The full licence texts are in each project's repository at the source given.
Future release packages will carry them alongside the program.
