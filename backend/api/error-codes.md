# Error codes

Every error response has this body (the `Error` schema in `openapi.yaml`):

```json
{"error": {"code": "not_found", "message": "route not found"}}
```

`code` is stable and safe to switch on. `message` is for people and may change.
422 validation errors also carry `fields`, a map from request field name to a code.

| Code                 | HTTP status | Meaning                                                                 |
| -------------------- | ----------- | ----------------------------------------------------------------------- |
| `invalid_json`       | 400         | The body is empty, malformed, has an unknown field, a wrong type, or more than one JSON value. |
| `not_found`          | 404         | No route matches the path.                                              |
| `method_not_allowed` | 405         | The route exists but does not accept this HTTP method.                  |
| `body_too_large`     | 413         | The request body is larger than 1 MB.                                   |
| `internal_error`     | 500         | Unexpected server error (for example a panic). Details are only in the server log, under the request ID. |
| `db_unavailable`     | 503         | `/readyz` only: the database did not answer a ping within 2 seconds.    |

Constants for these live in `backend/internal/httpx/json.go`, except `db_unavailable`,
which is in `backend/cmd/api/health.go`. When you add a code, add a row here in the same change.
