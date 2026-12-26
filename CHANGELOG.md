# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.0] - 2026-12-26

Final release. This project is no longer maintained. Use the
[official Go SDK](https://github.com/incident-io/sdk-go) instead.

### Deprecated

- The whole module, in favour of the official Go SDK.

### Known issues

- `ScheduleConfig` does not match the API specification: it leaves out the users
  and handovers of each rotation. Do not use `Schedules.Create` or
  `Schedules.Update` with a `Config`, because it may remove people from an on-call
  schedule. This also affects v0.1.0.

### Added

- `ListAll` iterators that follow pagination for incidents, incident updates,
  incident timeline items, actions, alerts, schedules, users and catalog entries,
  and `Schedules.ListAllOverrides` (#30).
- Escalations (v3): create, list (with filters and `ListAll`), get, reassign,
  respond, cancel and check permissions (#31).
- Escalation paths and escalation path templates (v3): create, list (with
  `ListAll`), get, update and archive (#34).
- Incident statuses: create, list, get, update and delete (#35).
- `WithRetryPolicy` option to wait and retry requests that exceed a rate limit.
  Retries are off by default (#36).
- `ErrorResponse` exposes the request ID, rate limit details, and the message,
  field and metadata of each error (#32).

### Changed

- `ErrorResponse.Errors` is a slice of the named type `ErrorDetail` instead of an
  anonymous struct. Code that reads its fields is unaffected (#32).
- Use Go 1.27.5 in CI and update golangci-lint to v2.16 (#29).

### Fixed

- API errors now include the message returned by the API. `ErrorResponse.Detail`
  was always empty, because the API returns messages in `errors` (#32).

## [0.1.0] - 2026-10-10

First tagged release.

### Added

- Client for the Incident.io API with functional options, context support and
  typed `ErrorResponse` errors.
- Incidents: create, list (with filters and pagination), get, edit and import
  postmortem documents (#16).
- Custom fields, actions (v3) and workflows: create, list, get, update and
  delete (#16).
- Schedules: CRUD, entries and overrides (#16).
- Severities, incident types, incident roles and users (list) (#16).
- Incident updates (list, create), incident timeline items (list, create),
  incident participants (list) and `Users.Get` (#19).
- Alerts (list with filters, get, resolve, add/remove/set tags) and alert
  sources (CRUD) (#20).
- Catalog types (CRUD and update schema) and catalog entries (CRUD and bulk
  update) (#21).
- Idempotency keys are generated automatically for create calls that require
  them.

### Changed

- Share request and decode helpers across all services, with no change to the
  public API (#18).
- Use Go 1.27.2 in CI and update golangci-lint to v2.14 (#15).
- Raise test coverage to over 97% (#17).

[0.2.0]: https://github.com/cpanato/go-incident-io/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/cpanato/go-incident-io/releases/tag/v0.1.0
