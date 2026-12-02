| id | path | method | class | operationId | declared_responses | served_outcome | detail |
|---|---|---|---|---|---|---|---|
| SHIM-DRIFT-001 | /auth/{providerID} | DELETE | OUTCOME-MISMATCH | auth.remove | 200,400 | 405 | declared 200,400, served 405 |
| SHIM-DRIFT-002 | /formatter | GET | NOT-SERVED | formatter.status | 200,400 |  | no shim route at all; net/http default 404 |
| SHIM-DRIFT-003 | /global/upgrade | POST | NOT-SERVED | global.upgrade | 200,400 |  | no shim route at all; net/http default 404 |
| SHIM-DRIFT-004 | /provider/{providerID}/oauth/authorize | POST | NOT-SERVED | provider.oauth.authorize | 200,400 |  | no shim route at all; net/http default 404 |
| SHIM-DRIFT-005 | /session/{sessionID}/fork | POST | OUTCOME-MISMATCH | session.fork | 200,400,404 | 501 | declared 200,400,404, served 501 |
| SHIM-DRIFT-006 | /session/{sessionID}/init | POST | OUTCOME-MISMATCH | session.init | 200,400,404 | 501 | declared 200,400,404, served 501 |
| SHIM-DRIFT-007 | /sync/steal | POST | NOT-SERVED | sync.steal | 200,400 |  | no shim route at all; net/http default 404 |
| SHIM-DRIFT-008 | /tui/submit-prompt | POST | OUTCOME-MISMATCH | tui.submitPrompt | 200,400 | 501 | declared 200,400, served 501 |
