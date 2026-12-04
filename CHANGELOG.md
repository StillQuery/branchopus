# Changelog

All notable changes to Branchopus are documented in this file.

## [0.1.3] - 2026-12-04

### Added

- Right-click context menu on empty canvas to export the currently displayed branching tree as a high-DPI PNG image (with automatic size safety scaling and native save dialog) or copy it as a plain-text directory tree.
- App version badge next to the top-left brand name, read directly from `wails.json`.
- Reset-view button at the bottom right of the canvas and `Esc` shortcut to dismiss open popups and context menus.

### Changed

- Expanding, collapsing, or lazy-loading a directory now preserves the current zoom level and anchors the clicked node in place instead of resetting the entire viewport.
- Canvas panning now responds only to left-button drag so right-click menu gestures no longer shift the view.
- Removed the non-functional double-click open action (blocked by Wails `file://` URL validation) and kept File Explorer opening in the node context menu.

## [0.1.2] - 2026-11-27

### Added

- Hover details for every tree node, including its full name, absolute path, type, and relevant file count.

### Fixed

- Lazy-loaded child pages now reset with each search, type filter, root, or branch change.
- Stale child-page responses can no longer merge into a newer query result.

## [0.1.1] - 2026-11-26

### Added

- Context-menu actions to open any node in File Explorer and copy its absolute path.
- File nodes are selected automatically when their containing directory opens.

## [0.1.0] - 2026-11-26

### Added

- Local folder indexing and true branching-tree rendering.
- File-extension filters and name search with ancestor-path preservation.
- Safe rendering limits with complete root-to-match paths.
- One-shot expansion depth controls.
- Branch focus and “set as root” context-menu actions.
- Lightweight in-app folder picker.
- Multi-size Windows icon and Branchopus branding.
