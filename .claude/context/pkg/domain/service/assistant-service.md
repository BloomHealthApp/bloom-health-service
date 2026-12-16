# assistant-service

`assistant-service.go` turns one command into proposed actions; `assistant-tools.go` holds the tool schemas and `parseAssistantAction`.

- It never writes habit data. The app applies actions through its own offline-first writes, so sync, time windows and the owner guard behave as for a tap.
- The daily cap (`assistant.dailyCap`) is counted in MongoDB because the in-memory rate limiter doesn't hold across Vercel instances. A failed model call still counts.
- One model round: tool results are never sent back.
- A new tool needs: a schema and a `parseAssistantAction` case here, a `zod` schema and a planned action in the app's `features/assistant/habitActions.ts`, and both copies of the API contract.
