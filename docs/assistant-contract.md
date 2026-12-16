# Assistant queue contract (bloom-health-service ⇄ bloom-health-task-worker)

The voice assistant is split across two services that share one MongoDB database, like chat (`chat-contract.md`):

- **bloom-health-service** owns the REST API (`docs/api-contract.md`, "Voice assistant"), builds the prompt and tool list, queues the command and checks the model's answer. It never calls a model and holds no model API key.
- **bloom-health-task-worker** claims commands, calls the model and stores the answer unchanged.

Both repos keep an identical copy of this file. A change to a field or rule must land in both.

## Collection `assistantCommands`
| Field | Type | Written by | Notes |
|---|---|---|---|
| `_id` | string (UUID) | service | |
| `userId` | string | service | the only user who may read the command |
| `status` | `pending` \| `running` \| `succeeded` \| `failed` | both | clients see `running` as `pending` |
| `attempt` | int | worker | `$inc` on each claim |
| `runAt` | date | service, worker | not claimable before this |
| `lockedUntil` | date \| null | worker | lease of the running attempt |
| `model`, `reasoningEffort`, `maxTokens`, `temperature` | | service | passed to the model |
| `messages` | `{role, content}[]` | service | private: never log. Emptied by the worker on a final status |
| `toolsJson` | string | service | OpenAI tool list as JSON text. Emptied on a final status |
| `habitsJson` | string | service | the habits sent with the command, to check tool calls against. Private |
| `content` | string | worker | the model's text, may be empty. Private |
| `toolCalls` | `{name, arguments}[]` | worker | `arguments` is the model's raw JSON text. Private |
| `errorCode` | string | worker | set when `failed` |
| `createdAt`, `updatedAt` | date | both | |
| `expiresAt` | date | service | `createdAt` + 10 minutes; a TTL index deletes the document |

## Indexes (created by the service)
`{status: 1, runAt: 1, createdAt: 1}`, `{userId: 1}`, `{expiresAt: 1}` with TTL.

## Lifecycle
1. **Enqueue (service).** Insert `pending`, `attempt 0`, `runAt = now`. Answer `202` with the id.
2. **Claim (worker).** `findOneAndUpdate({status: "pending", runAt: {$lte: now}, createdAt: {$gt: now - 30 s}}, sort {createdAt: 1})` → `running`, `$inc attempt`, `lockedUntil`.
3. **Settle (worker).** Every update filters `{_id, status: "running", attempt}`:
   - an answer → `succeeded`, `content`, `toolCalls`;
   - network error, 429 or 5xx on the first attempt, with any `Retry-After` of 5 s or less → `pending`, `runAt` at least 1 s ahead;
   - otherwise → `failed` with `errorCode`.
4. **Read (service).** The app polls. An unfinished command older than 30 s is reported `failed` (`expired`); nothing reaps it, the TTL removes it.

## Privacy
A command holds the user's words, habit titles and today's progress, so it lives for at most about 10 minutes and account erasure deletes it. Neither service logs its contents. Period, gender, rest days and notes are never part of it.
