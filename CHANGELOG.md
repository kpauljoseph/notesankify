# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- One-click updates on macOS and Windows. The app downloads the next
  release in the background, verifies its signature, and offers
  "Restart now". Linux keeps the download link. Turn background downloads
  off with the "Download updates automatically" checkbox.
- The app now identifies itself with its version and platform when it
  checks notesankify.com for updates, and says whether this is its first
  check of the week or of the month. Nothing else is sent and no
  identifier is stored.

### Changed
- Upgrade Fyne from 2.5.3 to 2.8.1.
- Version comparison is now numeric, so 1.10 sorts after 1.9.
- The app registers with the desktop under its bundle identifier, so
  preferences persist and the folder dialog remembers the last folder.

### Fixed
- macOS: clicking Browse no longer triggers a chain of privacy prompts for
  Desktop, Documents, Downloads, Photos, Music and network volumes. The folder
  picker now checks folders with a stat call instead of reading them, and opens
  in the last chosen folder, or in `~/NotesAnkify`, instead of the home
  directory. macOS asks only when a protected folder is actually opened. (#29)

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