# Stats API (`get-stats-summary.go`)

Service: [stats-service.md](../../../../domain/service/stats-service.md). Contract section: Stats.

| Route | Access | Success |
|---|---|---|
| `GET /stats/summary?from&to` | both | 200 summary |

## Rules
- Viewers get the owner's numbers.
- `restDay` must never say why a day is neutral, because that would expose period days.

## Gotchas
- `to` defaults to the owner's today, and `from` to 29 days before `to`.
- The range only limits `days` and workout totals. Streaks and milestones are always computed over all history.
- Milestones (`scoring.Milestones`) are 3, 7, 14, 30, 60, 100, 180 and 365 days, the same list as the app's `MILESTONES`, where each one earns a gem badge. Change both together.
