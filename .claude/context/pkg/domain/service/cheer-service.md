# ICheerService (`cheer-service.go`)

Cheers: one-tap encouragements between friends (`keepGoing`, `proud`, `highFive`, `nudge`). The app shows them on Home and the friend's profile.

## Rules
- Same gate as messages: `acceptedFriend` (`friend-helper.go`). Anyone who isn't a live accepted friend, or yourself, is the same 404.
- A cheer holds only its kind. Never add a note, habit, streak or anything else: it would end up in a push on the lock screen.
- Daily cap: 5 cheers to the same friend per UTC day, counted in the database (`CountSentSince(from, to)`); `Retry-After` is the seconds to the next UTC day. `LimitCheers` only smooths bursts per instance.
- Not idempotent (the server picks the id): a retried send is another cheer, which the cap bounds.
- `Received` lists the last 30 days (filtered by date as well as the TTL), newest first, at most 50, and drops cheers from anyone who isn't a current friend (an unfriend whose cheer deletion failed) or is pending deletion. Each sender is loaded once.
- `MarkRead` marks every received cheer read; there's no per-friend read state.

## Push
Inline through `pushToUser` (3 s timeout, never fails the send, stale tokens dropped). The body comes from `cheerkind.PushBody` and names only the sender's first name and the kind. Data `{type: "cheer", from}`, Android channel `messages`.

## Related
`pkg/enums/cheerkind`, `pkg/infrastructure/mongorepo/cheer-repo.go`, `dm-service.md`, `connection-service.md` (unfriend deletes the pair's cheers), `_shared/privacy-invariants.md`.
