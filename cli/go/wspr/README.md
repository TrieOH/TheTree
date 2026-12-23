# wspr

`wspr` keeps your services' secrets in one place, and starts your apps with them.

```sh
go install trieoh.com/wspr@latest

wspr login
wspr create project shop
wspr import .env
wspr run -- npm run dev
```

`wspr` on its own shows every command, and `wspr docs` has short guides.

It talks to the WSPR we run, or to one you run yourself: see `wspr docs wspr-server`. The server is in [`api/wspr`](../../../api/wspr), and why it works this way is in [ADR-0028](../../../docs/adr/ADR-0028.md).

## Working on it

`go install .` here installs your copy. Its tests against a real server are in `api/wspr/internal/app`.

`servicekey` is the code both sides share: what a `WSPR_KEY` is and how it opens its secrets. Changing how it derives or encrypts would lock every service out.

A release is a `cli/go/wspr/vX.Y.Z` tag. `trieoh.com/wspr` is a page of `front/trieoh` that tells Go where this folder is, so it has to stay up.
