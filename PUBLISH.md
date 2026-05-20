# Publish `omniflash-sdk-go`

Go modules pull from a public Git repo + tag — no central registry upload.

1. Push the `golang/` folder as `github.com/beamtrace/omniflash-sdk-go` (path must match `go.mod`).
2. Tag a release:

```bash
cd golang
git tag v0.1.0
git push origin v0.1.0
```

3. The Go proxy auto-indexes on first `go get github.com/beamtrace/omniflash-sdk-go@v0.1.0`.
