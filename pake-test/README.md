# Pake test

Checks that the Pake shell can do what Transfer needs, before the real code is written.

1. Start the page: `go run .` in this folder. It listens on `127.0.0.1:8099` only.
2. Get the app: GitHub › Actions › **Pake test** › latest run › Artifacts › `pake-test`.
3. Install it, open it and go through the six checks on the page.

Uploaded data is counted and discarded, nothing is written to disk.
