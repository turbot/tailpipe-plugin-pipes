## [0.5.1] - 2026-12-22

This release changes only internal code, with nothing a user sees.

## [0.5.0] - 2026-12-15

- The plugin's Linux release binaries are statically linked, so they run on any Linux whatever its glibc. Each release is built with the Go version this repo pins. (#79)

## v0.4.1 [2025-07-02]

_Dependencies_

- Recompiled plugin with [tailpipe-plugin-sdk v0.9.1](https://github.com/turbot/tailpipe-plugin-sdk/blob/develop/CHANGELOG.md#v091-2025-07-02) that fixes collection state issues. ([#34](https://github.com/turbot/tailpipe-plugin-pipes/pull/34))

## v0.4.0 [2025-07-02]

_Dependencies_

- Recompiled plugin with [tailpipe-plugin-sdk v0.9.0](https://github.com/turbot/tailpipe-plugin-sdk/blob/develop/CHANGELOG.md#v090-2025-07-02) to support the `--to` flag and update tracking of collected data to support multiple separate time ranges. ([#30](https://github.com/turbot/tailpipe-plugin-pipes/pull/30))

## v0.3.1 [2025-06-04]

- Recompiled plugin with [tailpipe-plugin-sdk v0.7.1](https://github.com/turbot/tailpipe-plugin-sdk/blob/develop/CHANGELOG.md#v071-2025-06-04) that fixes an issue affecting collections using a file source. ([#26](https://github.com/turbot/tailpipe-plugin-pipes/pull/26))

## v0.3.0 [2025-06-03]

_Dependencies_

- Recompiled plugin with [tailpipe-plugin-sdk v0.7.0](https://github.com/turbot/tailpipe-plugin-sdk/blob/develop/CHANGELOG.md#v070-2025-06-03) that improves how collection end times are tracked, helping make future collections more accurate and reliable. ([#25](https://github.com/turbot/tailpipe-plugin-pipes/pull/25))

## v0.2.0 [2025-03-03]

_Enhancements_

- Standardized all example query titles to use `Title Case` for consistency. ([#17](https://github.com/turbot/tailpipe-plugin-pipes/pull/17))
- Added `folder` front matter to all queries for improved organization and discoverability in the Hub. ([#17](https://github.com/turbot/tailpipe-plugin-pipes/pull/17))

## v0.1.1 [2025-01-30]

_Bug fixes_

- Fixed table and source doc filenames to fix Hub build.

## v0.1.0 [2025-01-30]

_What's new?_

- New tables added
  - [pipes_audit_log](https://hub.tailpipe.io/plugins/turbot/pipes/tables/pipes_audit_log)
- New sources added
  - [pipes_audit_log_api](https://hub.tailpipe.io/plugins/turbot/pipes/sources/pipes_audit_log_api)
