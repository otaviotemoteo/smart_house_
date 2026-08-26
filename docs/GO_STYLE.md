# Go Style — Uber Guide Adoption Notes

The backend follows the [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md)
(audited 2026-07-20). This file documents **which rules apply where in this
codebase**, what an adoption pass changed, and which rules were consciously
skipped — so the "why does the code look like this?" answers are written down,
not tribal knowledge.

---

## Rules in effect, mapped to the code

| Guide rule | Where it lives here | Notes |
|---|---|---|
| **Exit in Main** (exit once, in main) | `cmd/server/main.go` — `main` only calls `run() error` and `os.Exit(1)` | `run()` owns all logic so deferred cleanups execute; `os.Exit` skips defers |
| **Verify Interface Compliance** | `cmd/server/main.go` — `var _ handler.Store = (*database.Store)(nil)` block | Placed in the composition root: the interfaces live at their consumers, which implementers must not import (cycle) |
| **Receivers and Interfaces / interfaces at the consumer** | `handler.Store`, `handler.Publisher`, `mqtt.StateStore`, `mqtt.Broadcaster` | Small consumer-side interfaces; concrete types injected in `main` |
| **Errors: wrap with `%w`, sentinel `Err…` vars** | everywhere; `database.ErrDeviceNotFound` + `errors.Is` → 404 in `handler` | Error strings lowercase, no trailing punctuation |
| **Don't Panic** | no `panic()` in any production path | Fatal boot problems return errors up to `run()` |
| **Avoid `init()` / Avoid Mutable Globals** | no `init()` anywhere; only consts + the compliance checks at package level | slog default logger is set once in `run()` |
| **Don't fire-and-forget goroutines** | `main.go`: hub goroutine closes `hubDone`, shutdown waits on it; WS pumps exit via conn close/hub signal; HTTP goroutine reports via `serveErr` and exits via `Shutdown` | Every goroutine has a known exit path and (where it matters) an observer |
| **Channel Size is One or None** — *scrutinized exception* | `websocket/hub.go`: `broadcast` (64) and per-client `send` (64) are deliberately buffered | The guide demands scrutiny, not prohibition. Answers: size absorbs MQTT bursts; overflow policy is drop-with-log (broadcast) / evict-slow-client (send); both documented at the declaration |
| **Use `"time"` to handle time** | `time.Duration` consts in `database`, `mqtt`, `websocket`, `main` | e.g. backoff and timeout values are `time.Duration`, never bare ints |
| **Avoid Naked Parameters** | `mqtt/client.go`: `false /* retained */`, `disconnectQuiesceMs` const | Bare booleans/numbers in calls get a name or an inline annotation |
| **Import Aliasing only on collision** | `handler`, `main` import `internal/websocket` unaliased | Alias removed in the adoption pass; nothing collides in those files |
| **Prefer strconv over fmt** | `config.getEnvInt` uses `strconv.Atoi` | |
| **Use field tags in marshaled structs** | `model.DeviceState`, `mqtt.statePayload` | JSON field names are explicit contracts, not reflection accidents |
| **Reduce Nesting / early return** | `handler.deviceFromParam`, `mqtt.handleStateMessage`, `database.UpsertDeviceState` | Error cases return early; happy path stays unindented |
| **Test Tables** | `internal/model/device_test.go`, `internal/config/config_test.go` | Cases as data, assertion logic once; `t.Setenv` + explicit unset helper for env isolation |
| **Group Similar Declarations / import grouping** | all files: stdlib / external / internal import groups; const blocks grouped | |
| **Initializing Structs with field names** | all struct literals (`Config{…}`, `http.Server{…}`, `url.URL{…}`) | |

## What the adoption pass changed (2026-07-20)

1. **`cmd/server/main.go`** — added the compile-time interface-compliance
   block; made the hub goroutine's exit observable (`hubDone`) and waited on it
   during shutdown; dropped the `ws` import alias.
2. **`internal/handler/handler.go`** — dropped the `ws` import alias.
3. **`internal/mqtt/client.go`** — named the disconnect quiesce period
   (`disconnectQuiesceMs`) and annotated the naked `false /* retained */`
   publish argument.
4. **Added the first tests** (`model`, `config`) in the guide's table-driven
   shape — until then CI's `go test ./...` step passed vacuously.

## Rules consciously *not* adopted (and why)

| Guide rule | Decision |
|---|---|
| **Prefix Unexported Globals with `_`** | Skipped. It's an Uber-internal convention that fights common Go idiom; this repo has almost no package-level state anyway. The guide's own "Be Consistent" rule wins. |
| **Functional Options** | Skipped. Constructors here take 2–4 required deps; options would add machinery with zero call-site benefit at this scale. Revisit if constructors grow optional knobs. |
| **`go.uber.org/atomic`** | Not needed — no shared counters/flags; all cross-goroutine state flows through channels (hub) or the DB. |
| **Copy Slices and Maps at Boundaries** (defensively everywhere) | Applied only where it matters: query results are freshly built per call; `Config` is passed as immutable-by-convention values. No caller mutates shared state today. |

## Keeping it honest

```bash
cd apps/backend
gofmt -l .        # must print nothing
go vet ./...
go test ./... -cover
golangci-lint run # same linter CI runs (backend.yml)
```

> Note: CI's golangci-lint action currently runs with default settings and no
> repo config. If a `.golangci.yml` is added later, align its enabled linters
> with the table above (errcheck, govet, staticcheck cover most of it) and pin
> the golangci-lint version to avoid v1/v2 config-format surprises.
