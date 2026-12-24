# Exit codes

Every command ends with one of these codes. They're stable, so scripts can rely on them.

| Code | Meaning | Typical cause |
| --- | --- | --- |
| 0 | Success | |
| 1 | Other error | Anything not listed below, such as an `upsert` into an entry that isn't a JSON array (HTTP 409). |
| 2 | Bad usage or input | A wrong flag, invalid JSON, or HTTP 400 or 415. |
| 3 | Not found | No entry has that key, or the API key belongs to another project (HTTP 404). For `upsert`, the server may be too old. |
| 4 | Not authorised | No key is set, or the server refused it (HTTP 401 or 403). |
| 5 | Conflict | Someone else changed the entry, or `--create` found one (HTTP 412). |
| 6 | Server or network error | HTTP 5xx, a timeout, or a DNS or TLS failure. |
| 7 | Too large | The body, or the array an `upsert` would store, is over the server's limit (HTTP 413). |

## Use them in a script

```bash
cyall get roadmap -o roadmap.md
case $? in
  0) echo "saved" ;;
  3) echo "no roadmap yet" ;;
  4) echo "check the API key" ;;
  *) echo "something else went wrong" ;;
esac
```

With `--json`, the same number is in the error object's `exitCode`.
