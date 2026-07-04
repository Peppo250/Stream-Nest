# StreamNest — V1 scaffold

## What's here so far (Phase 1 groundwork)

```
server/
  cmd/streamnest/main.go     # entrypoint: wires up /library and /stream routes
  internal/fsutil/           # folder tree walker + subtitle auto-discovery
  internal/stream/           # HTTP range-request video serving
  go.mod
```

## Run it locally (Windows, PowerShell)

1. Unzip this into a folder, e.g. `C:\dev\streamnest`
2. Open PowerShell in `C:\dev\streamnest\server`
3. Fetch dependencies:
   ```powershell
   go mod tidy
   ```
4. Set the folder you want to share and run the server:
   ```powershell
   $env:STREAMNEST_ROOT = "C:\Users\YourName\Videos"
   go run ./cmd/streamnest
   ```
   You should see:
   ```
   StreamNest server sharing "C:\Users\YourName\Videos" — listening on :8080
   ```
5. Test the folder listing in your browser or via curl:
   ```powershell
   curl http://localhost:8080/library
   ```
   This returns a JSON tree of your shared folder, with subtitle files already attached to their matching video entries (not shown as separate nodes).
6. Test streaming a file — pick a path from the `/library` JSON output, e.g. if it shows `Movies/Interstellar/Interstellar.mkv`:
   ```
   http://localhost:8080/stream/Movies/Interstellar/Interstellar.mkv
   ```
   Paste that URL directly into a `<video>` tag or VLC's "Open Network Stream" — seeking should work immediately because `http.ServeContent` handles Range headers for you.

## What this does NOT have yet
- Auth (anyone who can reach port 8080 can browse/stream — fine for local testing, not for real use)
- SQLite / users / permissions
- WebSocket events (dashboard, activity log)
- WireGuard mesh (remote access)
- The React client (still just testing via curl/VLC/browser)

## Next steps (in order)
1. **Verify Step 1–6 above work end to end on your machine.**
2. Add the React client (`client/`) with a folder browser + `<video>` player pointed at `/stream/...`
3. Add SQLite (`internal/db/`) for users + folder permissions
4. Add JWT auth middleware in front of `/library` and `/stream/`
5. Only after all of Phase 1 works on LAN: start the Phase 0 WireGuard/tsnet spike for remote access
