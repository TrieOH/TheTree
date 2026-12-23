# WSPR

WSPR (Whisper) keeps a service's secrets and hands them over when it starts. The service itself holds one secret, its `WSPR_KEY`.

The design and the reasons for it are in [ADR-0028](../../docs/adr/ADR-0028.md).

- `cmd/wspr-server` is the API, plus the admin commands
- [`cli/go/wspr`](../../cli/go/wspr) is the `wspr` command people and services use, a module of its own

## Start it

```sh
cp api/wspr/.example.env api/wspr/.env   # fill in WSPR_ROOT_KEY and WSPR_POSTGRES_PASSWORD
just run wspr                            # http://localhost:8084
docker compose exec wspr ./wspr-server admin create
```

If you forget the password, use `admin reset-password` in place of `admin create`. It also ends every session.

## Run Informd from it

Install the command, then log in and copy Informd's `.env` into WSPR:

```sh
(cd cli/go/wspr && go install .)

wspr profile add local http://localhost:8084
wspr login
wspr create project informd    # call its first environment local
wspr import api/informd/.env
wspr run -- just run informd
```

`wspr` puts the secrets in the terminal's environment. Informd's container gets the ones listed in `compose.yml`, and its database and migrations read them there too. They win over `api/informd/.env`, so after the import you can delete that file.

After a change, like `wspr set APP_NAME=Forms`, stop it and run it again. `just run informd` alone uses only the `.env`.

## Use it every day

`wspr login` once, then the commands work from any folder. `wspr run -- <command>` starts anything with your secrets. `wspr list` shows every project and environment you have, and `wspr status` shows your login and which one is in use.

If you have several projects or environments, it asks which one. `wspr use` saves your answer. `wspr run informd dev -- <command>` says it just once.

Each WSPR you use is a profile, with its own login and project in use. `wspr profile add` adds one, and `wspr profile` switches between them.

## Hosting it elsewhere

Set `CLIENT_IP_HEADER` to match what is in front of WSPR. The login limit counts attempts per IP address, and a wrong value lets anyone fake theirs. `.example.env` explains the choices.

Back up `WSPR_ROOT_KEY` outside WSPR before you store anything real. Without it, every secret is lost.
