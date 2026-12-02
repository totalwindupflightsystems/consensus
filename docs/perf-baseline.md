# Single-user performance baseline

This is a historical observation, not a current performance guarantee.

- **Host:** bunker-mvp agent `dogfood-cons-1016`, 8 cores.
- **Build SHA:** `c9b7747` (fresh build from the then `origin/master`).
- **Backend:** SQLite. **Provider:** real DeepSeek v4 via the OpenAI provider.
- **Method:** curl timing and status polls every 2 seconds, measuring from
  message POST until session status `idle`.

| Measurement | Result |
| --- | --- |
| Warm second question in a live session, 2-iteration answer | ~83 seconds wall time; 1,394 output tokens |
| Cold new session and first answer | Same order; less than 120 seconds, bounded by the poll loop (the exact cold timing was mangled in the transcript) |
| `POST /api/v1/sessions` | 35 ms |
| Message POST | 22–48 ms |
| Health `db_latency_ms` | 0.18–0.2 ms |

At single-user interactive scale, the observed verdict was no product-side
hot spot noticeable compared with the LLM; no profile was taken. Loadprobe is
the next measurement only if concurrency performance is questioned.
