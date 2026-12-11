# IChallengeService (`challenge-service.go`)

Challenges: two friends each keep one of their own habits for 7 or 30 days (`challengestatus.Lengths`) and see the days the other completed it.

## Rules
- Gate: `acceptedFriend` (`friend-helper.go`), plus `IStatsService.OwnsSpace` for the friend on create; a viewer friend is the same 404 as a stranger. Every `/challenges/{id}` route goes through `member`: a 404 unless the caller is one of the two members and they're still friends.
- Each member picks their own habit through `IStatsService.ChallengeHabit` (an active habit in the space they own). Title and icon are copied onto the member when picked, so a rename later doesn't show.
- Limits: one pending invite per pair, either way (`PendingForPair`); at most `MaxOpenChallenges` (3) pending or active for the creator, and 3 active for the acceptor. `LimitChallenges` bounds invites per user so withdraw-and-resend can't flood a friend with pushes.
- Start is the day after the acceptor's local today; `endDate = start + days - 1`. Dates are calendar strings, and each member's progress uses their own timezone.
- Every status change is a compare-and-swap on the stored status (`IChallengeRepo.Replace`), so accept vs cancel or two lazy completions can't both win. A lost change is `409` (`challenge_not_pending` / `challenge_changed`).
- Completion is lazy: `view` completes an active challenge once both members' local today is past `endDate`. Only the request that wins the swap pushes "is done" to both; a loser reloads.
- `Leave` on an ended challenge is a no-op 204, so the app can retry it.
- `List` drops challenges with anyone who isn't a current friend (an unfriend whose deletion failed) or is pending deletion, like cheers.

## Privacy
Progress comes only from `IStatsService.HabitProgress`: the dates the habit was complete (`scoring.Status == Complete`), never values, missed days or rest days, so a quiet day looks the same whatever the reason (rest days can be period days). Pushes name the friend and the length, never the habit, because they show on the lock screen.

## Push
Through `pushToUser`: invite to the friend, accepted to the creator, done to both. Data `{type: "challenge", id}`, channel `messages`. Decline, withdraw and leave send none.

## Related
`pkg/enums/challengestatus`, `pkg/infrastructure/mongorepo/challenge-repo.go`, `stats-service.md` (`HabitProgress`), `connection-service.md` (unfriend deletes the pair's challenges), `_shared/privacy-invariants.md`.
