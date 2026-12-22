# Pake test

Checks that the Pake shell can do what Transfer needs, before the real code is written.

1. Start the page: `go run .` in this folder. It listens on `127.0.0.1:8099` only.
2. Get the app: GitHub › Actions › **Pake test** › latest run › Artifacts › `pake-test`.
3. Install it, open it and go through the checks on the page. The top of the page says whether it runs in Pake or in a browser.
4. Install 1.0.1 over 1.0.0 without uninstalling, for the last check.

Uploaded data is counted and discarded, nothing is written to disk.
