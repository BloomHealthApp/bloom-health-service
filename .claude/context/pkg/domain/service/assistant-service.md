# assistant-service

`assistant-service.go` queues one command (`Submit`) and turns the answer into proposed actions (`Result`); `assistant-tools.go` holds the tool schemas and `parseAssistantAction`.

- It never writes habit data. The app applies actions through its own offline-first writes, so sync, time windows and the owner guard behave as for a tap.
- The daily cap (`assistant.dailyCap`) is counted in MongoDB because the in-memory rate limiter doesn't hold across Vercel instances. A command the model fails still counts.
- The model is called by `bloom-health-task-worker`, never here (`docs/assistant-contract.md`, identical in both repos). The prompt and tools are built here and queued whole, so tool definitions and their validation stay together.
- Tool calls are validated when read, against the habits stored with the command.
- `GET` reports an unfinished command past `AssistantCommandWait` as `expired`, so a stopped worker needs no reaper.
- Turn `assistant.enabled` on only where a worker that claims `assistantCommands` is running.
- One model round: tool results are never sent back.
- A new tool needs: a schema and a `parseAssistantAction` case here, a `zod` schema and a planned action in the app's `features/assistant/habitActions.ts`, and both copies of the API contract.
