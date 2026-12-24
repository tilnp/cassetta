# Deploying Cassetta

One Docker image, one volume, no other service. This page is for the person who runs the server; what the app does is in
[usage.md](usage.md).

- [Before you start](#before-you-start)
- [Docker](#docker)
- [Compose, behind Nginx Proxy Manager](#compose-behind-nginx-proxy-manager)
- [Settings](#settings)
- [Health checks](#health-checks)
- [Upgrading](#upgrading)
- [Going back to an older version](#going-back-to-an-older-version)

## Before you start

You need Docker, and for access over the internet a domain and a reverse proxy that does HTTPS. Until images are published,
build the image from a clone of the repository:

```bash
docker build -t cassetta .
```

**Signing in needs HTTPS.** Cassetta's session cookie is only for HTTPS. Over plain HTTP the sign-in seems to work, but the next page load
signs you out. The only exception is `http://localhost` in Chrome and Firefox. So before you sign in for the first time, do one of these:

- **Use HTTPS** through a reverse proxy, as [below](#compose-behind-nginx-proxy-manager).
- **On a network you trust, and only there,** put `CASSETTA_SECURE_COOKIES=false` into the settings. Your password and your session then
  cross the network unencrypted. Never do this with access from the internet.

## Docker

1. Choose an admin password of at least 15 characters and make its hash. The command asks for the password twice and prints one
   line that starts with `$argon2id$`. Cassetta never stores the password itself.

   ```bash
   docker run --rm -it cassetta hash-password
   ```

2. Create the file `cassetta.env` with that line after the `=`, without quotes or spaces:

   ```text
   CASSETTA_ADMIN_PASSWORD_HASH=$argon2id$v=19$m=65536,t=3,p=4$...
   CASSETTA_TIMEZONE=Europe/Ljubljana
   ```

   The other [settings](#settings) go into the same file.

3. Start Cassetta. Port 8080 is published on this machine only, for the reverse proxy next to it:

   ```bash
   docker run -d --name cassetta --restart unless-stopped -p 127.0.0.1:8080:8080 \
     -v cassetta-data:/data --env-file cassetta.env cassetta
   ```

4. Check that it is ready: `docker ps` shows the container as `healthy`. If it isn't running, `docker logs cassetta` names the
   setting that is wrong.

5. Open Cassetta through your proxy's HTTPS address, sign in and follow [the first run](usage.md#first-run).

A named volume starts out writable for the image's user. A host directory in its place must be writable by UID 65532. The database
must be on a local disk, not on a network share.

## Compose, behind Nginx Proxy Manager

This runs [Nginx Proxy Manager](https://nginxproxymanager.com) (tested with 2.17.1) and Cassetta together. Only the proxy
is reachable from outside; Cassetta publishes no port. Make `cassetta.env` as in [Docker](#docker), steps 1 and 2, and save this next to
it as `compose.yaml`:

```yaml
services:
  proxy:
    image: jc21/nginx-proxy-manager:2.17.1
    container_name: proxy
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
      - "127.0.0.1:81:81" # the proxy's admin page, on this machine only
    volumes:
      - proxy-data:/data
      - proxy-certificates:/etc/letsencrypt
    networks:
      web:
        ipv4_address: 172.30.0.2 # fixed: Cassetta trusts this address

  cassetta:
    image: cassetta
    container_name: cassetta
    restart: unless-stopped
    env_file:
      - path: cassetta.env
        format: raw # as it is: Compose would replace the $ signs in the hash
    environment:
      CASSETTA_TRUSTED_PROXIES: 172.30.0.2/32
    volumes:
      - cassetta-data:/data
    networks:
      - web
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]

networks:
  web:
    ipam:
      config:
        - subnet: 172.30.0.0/24
          ip_range: 172.30.0.128/25 # for the other containers, so that none takes the proxy's address

volumes:
  proxy-data:
  proxy-certificates:
  cassetta-data:
    name: cassetta-data
```

`format: raw` needs Docker Compose 2.30 or newer. If 172.30.0.0/24 is taken on your network, change all four lines with a 172.30 address.

```bash
docker compose up -d
```

## Settings

Cassetta reads these environment variables when it starts. An empty value means the default. An invalid one stops it, with a message
that names the variable and never its value. What you change while it runs (timezone, schedule, guest access) is in the web app's settings.

| Variable | Default | Purpose |
|---|---|---|
| `CASSETTA_ADMIN_PASSWORD_HASH` | (required by `serve`) | argon2id hash of the admin password, from `cassetta hash-password` |
| `CASSETTA_DATA_DIR` | `/data` | Database, snapshots, caches (an absolute path without `%`, `?` or `#`) |
| `CASSETTA_LISTEN_ADDR` | `:8080` | HTTP listen address (port `0` picks a free port: for tests only, `cassetta healthcheck` can't follow it) |
| `CASSETTA_TIMEZONE` | `UTC` | Initial IANA timezone for day/week/month boundaries; its rules are the tzdata built into the binary, never the host's |
| `CASSETTA_TRUSTED_PROXIES` | (none) | Comma-separated CIDRs of reverse proxies whose `X-Forwarded-For` names the client (for the sign-in wait); an IPv4 network in its IPv4 form (`10.0.0.0/8`), an IPv4-mapped one (`::ffff:10.0.0.0/104`) is refused |
| `CASSETTA_SECURE_COOKIES` | `true` | `false` only for plain HTTP on a trusted network (the session cookie loses `Secure` and its `__Host-` prefix; no HSTS) |
| `CASSETTA_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `CASSETTA_CONTACT` | (none) | Your email address or an http(s) URL, sent to ListenBrainz in the User-Agent (`cassetta/<version> (<contact>)`) so it can reach you about your requests; never logged. Unset: `cassetta/<version>` |
| `SQLITE_TMPDIR` | `/data` in the image, else the system's | Where SQLite puts the temp files of large sorts (deleted at once); a very large import needs about as much space there as the database |

Each variable can also come from a file, for example a Docker secret: add `_FILE` to the name and give the file's path. This doesn't apply
to `SQLITE_TMPDIR`, which SQLite reads itself.

**The password hash contains `$` signs.** `docker run --env-file` and Compose's `format: raw` take it as it is. Elsewhere Compose replaces what
follows a `$`: write each `$` as `$$` in `compose.yaml`, or put the hash in a file and use `CASSETTA_ADMIN_PASSWORD_HASH_FILE`.

**To change the password,** make a new hash and recreate the container with it. This ends every session. The password may have 15 to
1,024 characters. It is put into Unicode's NFC form before hashing, so an accented letter matches however your keyboard writes it.

**Sessions** last 30 days, or until 7 days pass without a request. After 5 failed sign-ins from one address, each further attempt has to
wait: 1 second at first, then twice as long each time, up to 15 minutes. There is no lockout.

## Health checks

| Check | Healthy means |
|---|---|
| `GET /livez` | The process runs. |
| `GET /readyz` | The database answers, its schema fits this version, and the work at startup is done. 503 until then. |
| `docker ps` | The image asks `/readyz` by itself and shows `healthy`. |

Both addresses need no sign-in, so a monitor such as Uptime Kuma can use them. ListenBrainz being down never makes Cassetta unhealthy.

To check the database itself, run this. It only reads, and exits with 1 if something is wrong:

```bash
docker exec cassetta /cassetta check
```

## Upgrading

A new version may change the database's schema. It does so by itself when it starts, and there is no way back other than
the data from before. So **copy the database first, with Cassetta stopped**:

1. Stop Cassetta:

   ```bash
   docker stop cassetta
   ```

2. Copy the database into a new directory. `cassetta.db-wal` is usually gone after a clean stop; if it is there, it holds
   the newest data and belongs to the copy. Go on only if the last line says `copy complete`: after an error (a full disk,
   for example) the copy is useless.

   ```bash
   backup="$PWD/cassetta-before-upgrade-$(date +%Y%m%d-%H%M%S)"
   mkdir "$backup"
   docker run --rm -v cassetta-data:/data:ro -v "$backup":/backup busybox sh -c '
     for f in cassetta.db cassetta.db-wal; do
       if [ "$f" = cassetta.db ] || [ -e "/data/$f" ]; then
         cp -a "/data/$f" /backup/ && cmp "/data/$f" "/backup/$f" || exit 1
       fi
     done
     echo "copy complete"'
   ```

3. Start the new version on the same volume, with the same settings as before:

   ```bash
   docker rm cassetta
   docker run -d --name cassetta -p 8080:8080 -v cassetta-data:/data --env-file .env cassetta:v0.2.0
   ```

4. Check that it is ready: `docker ps` shows the container as `healthy`.

Keep the copy until you are sure that you stay on the new version.

## Going back to an older version

An older version refuses to start on a database that a newer one has changed, before it writes anything. The container
exits with code 1 (under a restart policy it restarts in a loop), and `docker logs cassetta` shows one error that names
both schema versions:

```text
the database's schema version (6) is newer than the latest this version of Cassetta knows (5): run a version that knows it, or restore a copy of the database made before the upgrade
```

No setting overrides this. Either run the newer version again, or put the copy from before the upgrade back:

1. Stop and remove the container:

   ```bash
   docker stop cassetta
   docker rm cassetta
   ```

2. Replace the database with the copy. In a new shell, first set `backup` to the path of the directory from the upgrade. The
   command moves the newer database aside, into `cassetta-newer` on the volume, with its `-wal` and `-shm` files: a `-wal`
   file left from the newer database must never be next to the older one. Go on only if the last line says
   `copy restored`.

   ```bash
   docker run --rm -v cassetta-data:/data -v "$backup":/backup:ro busybox sh -c '
     test -s /backup/cassetta.db && mkdir /data/cassetta-newer &&
     mv /data/cassetta.db* /data/cassetta-newer/ &&
     cp -a /backup/cassetta.db* /data/ &&
     chown 65532:65532 /data/cassetta.db* &&
     echo "copy restored"'
   ```

3. Start the old version:

   ```bash
   docker run -d --name cassetta -p 8080:8080 -v cassetta-data:/data --env-file .env cassetta:v0.1.0
   ```

4. Once `docker ps` shows it as `healthy` and your statistics are there, delete the newer database:

   ```bash
   docker run --rm -v cassetta-data:/data busybox rm -r /data/cassetta-newer
   ```

Everything since the copy is gone: settings go back to what they were, and listens stored since then are missing until the
next sync with ListenBrainz or an import brings them back. Sign-ins from before the copy count again, also one you have signed
out of since; to end them all, change the admin password.
