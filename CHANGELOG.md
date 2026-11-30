# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed
- Upgrade Fyne from 2.5.3 to 2.8.1.

### Fixed
- macOS: clicking Browse no longer triggers a chain of privacy prompts for
  Desktop, Documents, Downloads, Photos, Music and network volumes. The folder
  picker now checks folders with a stat call instead of reading them, and opens
  in the last chosen folder, or in `~/NotesAnkify`, instead of the home
  directory. macOS asks only when a protected folder is actually opened. (#29)
- Linux: the app no longer crashes with a segmentation fault on start. The
  Linux package was linked by an old toolchain in the fyne-cross build image
  that placed glibc's `stderr` and `environ` at the same address, so the first
  environment lookup crashed before the window opened. The build now pulls a
  current image, and `make linux-app` refuses a package with this fault.
  (#28, #25)
- `make build` and `make run-gui` point at `cmd/notesankify-gui`, and
  `make build` no longer needs the macOS-only icon tools.

## [1.0.0] - 2025-02-07

### Added
- 1.0.0 launch!

### Changed
- N/A

### Deprecated
- N/A

### Removed
- N/A

### Fixed
- N/A

### Security
- N/A

## [0.1.0] - 2024-12-30

### Added
- Initial release of NotesAnkify
- PDF to Anki flashcard conversion
- Support for multiple page processing modes
- Automatic deck creation and organization
- GUI interface
- Support for Mac/Windows/Linux

[Unreleased]: https://github.com/kpauljoseph/notesankify/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/kpauljoseph/notesankify/releases/tag/v0.1.0