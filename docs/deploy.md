# Deploying Cassetta

One Docker image, one volume, no other service. This page is for the person who runs the server; what the app does is in
[usage.md](usage.md).

- [Before you start](#before-you-start)
- [Docker](#docker)
- [Compose, behind Nginx Proxy Manager](#compose-behind-nginx-proxy-manager)
- [Another reverse proxy](#another-reverse-proxy)
- [Settings](#settings)
- [Cover art](#cover-art)
- [Health checks](#health-checks)
- [Backups](#backups)
- [Restoring a backup](#restoring-a-backup)
- [Upgrading](#upgrading)
- [Going back to an older version](#going-back-to-an-older-version)

## Before you start

You need Docker on an amd64 or arm64 machine, and for access over the internet a domain and a reverse proxy that does HTTPS.

The image is `ghcr.io/tilnp/cassetta`. This page uses its tag `0.6`, the newest 0.6 version. `0.6.0` is exactly that version, and `latest` the newest of
all, which may be one that breaks something. The [changelog](../CHANGELOG.md) says what changed.

You can also build the image yourself, from a clone of the repository and with Docker 25 or newer: `docker build -t cassetta .` Then use `cassetta` in
place of `ghcr.io/tilnp/cassetta:0.6` everywhere on this page.

**Signing in needs HTTPS.** Cassetta's session cookie is only for HTTPS. Over plain HTTP the sign-in seems to work, but the next page load
signs you out. The only exception is `http://localhost` in Chrome and Firefox. So before you sign in for the first time, do one of these:

- **Use HTTPS** through a reverse proxy, as [below](#compose-behind-nginx-proxy-manager).
- **On a network you trust, and only there,** put `CASSETTA_SECURE_COOKIES=false` into the settings. Your password and your session then
  cross the network unencrypted. Never do this with access from the internet.

## Docker

1. Choose an admin password of at least 15 characters and make its hash. The command asks for the password twice and prints one
   line that starts with `$argon2id$`. Cassetta never stores the password itself.

   ```bash
   docker run --rm -it ghcr.io/tilnp/cassetta:0.6 hash-password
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
     -v cassetta-data:/data --env-file cassetta.env ghcr.io/tilnp/cassetta:0.6
   ```

4. Check that it is ready: `docker ps` shows the container as `healthy`. If it isn't running, `docker logs cassetta` names the
   setting that is wrong.

5. Open Cassetta through your proxy's HTTPS address, sign in and follow [the first run](usage.md#first-run).

A named volume starts out writable for the image's user. A host directory in its place must be writable by UID 65532; in every command
on this page, put its path in place of `cassetta-data`. The database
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
    image: ghcr.io/tilnp/cassetta:0.6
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

### Limit sign-in attempts at the proxy

Cassetta slows down repeated sign-ins by itself. A limit at the proxy also keeps a flood of them away from it. Add it before the
proxy host below, which uses it. Save this as `login-limit.conf`:

```nginx
# Sign-ins only: an empty key isn't counted.
map $request_method $cassetta_login {
  default "";
  POST $binary_remote_addr;
}
limit_req_zone $cassetta_login zone=cassetta_login:1m rate=10r/m;
```

Put it into the proxy's configuration, and let the proxy check and load it:

```bash
docker compose exec -T proxy sh -c 'mkdir -p /data/nginx/custom && cat > /data/nginx/custom/http_top.conf' < login-limit.conf
docker compose exec proxy nginx -t
docker compose exec proxy nginx -s reload
```

### The proxy host

1. Open the proxy's admin page at `http://127.0.0.1:81` and create its admin account. For a server without a browser, forward the port
   first: `ssh -L 8181:127.0.0.1:81 you@server`, then open `http://127.0.0.1:8181`.
2. **Certificates › Add Certificate:** "Let's Encrypt via HTTP" gets a certificate for a domain that points to this server, with port 80
   reachable from the internet. "Custom Certificate" takes your own.
3. **Hosts › Proxy Hosts › Add Proxy Host**, on the Details tab: your domain in Domain Names, Scheme `http`, Forward Hostname / IP
   `cassetta`, Forward Port `8080`.
4. **SSL** tab: choose the certificate and turn on Force SSL and HTTP/2 Support.
5. **The gear icon** (Custom Nginx Configuration): paste this, then Save.

```nginx
# Pass uploads on as they arrive. 1 GiB is Cassetta's own limit for an import.
client_max_body_size 1g;
proxy_request_buffering off;

# Believe the connection's own address, not an X-Real-IP header from a private network.
set_real_ip_from 127.0.0.1;

location = /api/session {
  limit_req zone=cassetta_login burst=5 nodelay;
  limit_req_status 429;
  include conf.d/include/proxy.conf;
}
```

6. Open `https://` and your domain, sign in and follow [the first run](usage.md#first-run).

What the last step's settings are for:

- **Uploads:** without `proxy_request_buffering off`, the proxy stores each upload on its own disk before Cassetta sees any of it.
- **Whose address it is:** Nginx Proxy Manager believes an `X-Real-IP` header from any private address. Someone on your network could then
  pose as another client and get around the limits. `set_real_ip_from 127.0.0.1` stops that. If another proxy or a CDN stands in front of
  this one, all visitors seem to have its address; name its addresses there instead, as its documentation says.
- **The limit:** 10 sign-ins a minute from one address, and up to 5 more at once. After that the proxy answers 429. Reading and signing out
  aren't limited.

The limits count per address. If Docker hides your visitors' addresses, they all share one; the end of
`docker compose exec proxy tail /data/logs/proxy-host-1_access.log` shows which address the proxy sees.

A limit per address doesn't stop a flood from many addresses. It can keep you from signing in while it lasts; whoever is signed in
already isn't affected. **If you only sign in from your own network,** let the proxy refuse sign-ins from anywhere else. Guests can still read. Use
your network's range in this block, in place of the `location` block above:

```nginx
location = /api/session {
  limit_req zone=cassetta_login burst=5 nodelay;
  limit_req_status 429;
  include conf.d/include/proxy.conf;
  limit_except GET {
    allow 192.168.0.0/16;
    deny all;
  }
}
```

## Another reverse proxy

Any proxy works if it does this:

- **HTTPS** for visitors, plain HTTP to Cassetta.
- **The `Host` header** is passed on unchanged: Cassetta compares it with a request's `Origin`.
- **`X-Forwarded-For`** names the client, and `CASSETTA_TRUSTED_PROXIES` names the proxy's address as Cassetta sees it. Without it, all
  visitors share one sign-in wait. Trust the single address (`/32`), not a whole network.
- **Bodies up to 1 GiB** are allowed, or your export's size, and passed on as they arrive.
- **`POST /api/session`** has a rate limit.

For nginx on the same machine as the container from [Docker](#docker):

```nginx
map $request_method $cassetta_login {
  default "";
  POST $binary_remote_addr;
}
limit_req_zone $cassetta_login zone=cassetta_login:1m rate=10r/m;

server {
  listen 443 ssl;
  server_name cassetta.example.org;
  ssl_certificate /etc/nginx/cert.pem;
  ssl_certificate_key /etc/nginx/key.pem;

  client_max_body_size 1g;
  proxy_request_buffering off;
  proxy_http_version 1.1;
  proxy_set_header Host $host;
  proxy_set_header X-Forwarded-For $remote_addr;

  location / {
    proxy_pass http://127.0.0.1:8080;
  }
  location = /api/session {
    limit_req zone=cassetta_login burst=5 nodelay;
    limit_req_status 429;
    proxy_pass http://127.0.0.1:8080;
  }
}
```

Cassetta then sees Docker's gateway as the proxy. This prints the line for `cassetta.env`:

```bash
docker network inspect bridge -f 'CASSETTA_TRUSTED_PROXIES={{(index .IPAM.Config 0).Gateway}}/32'
```

Trust the gateway only while the port is published on 127.0.0.1, as above. Otherwise visitors can come through it too, and name any address.

## Settings

Cassetta reads these environment variables when it starts. An empty value means the default. An invalid one stops it, with a message
that names the variable and never its value. What you change while it runs (timezone, schedule, guest access, cover art) is in the web app's settings.

| Variable | Default | Purpose |
|---|---|---|
| `CASSETTA_ADMIN_PASSWORD_HASH` | (required by `serve`) | argon2id hash of the admin password, from `cassetta hash-password` |
| `CASSETTA_DATA_DIR` | `/data` | Database, safety copy, covers (an absolute path without `%`, `?` or `#`) |
| `CASSETTA_LISTEN_ADDR` | `:8080` | HTTP listen address (port `0` picks a free port: for tests only, `cassetta healthcheck` can't follow it) |
| `CASSETTA_TIMEZONE` | `UTC` | Initial IANA timezone for day/week/month boundaries; its rules are the tzdata built into the binary, never the host's |
| `CASSETTA_TRUSTED_PROXIES` | (none) | Comma-separated CIDRs of reverse proxies whose `X-Forwarded-For` names the client (for the sign-in wait); an IPv4 network in its IPv4 form (`10.0.0.0/8`), an IPv4-mapped one (`::ffff:10.0.0.0/104`) is refused |
| `CASSETTA_SECURE_COOKIES` | `true` | `false` only for plain HTTP on a trusted network (the session cookie loses `Secure` and its `__Host-` prefix; no HSTS) |
| `CASSETTA_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `CASSETTA_CONTACT` | (none) | Your email address or an http(s) URL, sent to ListenBrainz in the User-Agent (`cassetta/<version> (<contact>)`) so it can reach you about your requests; never sent to the Cover Art Archive, never logged. Unset: `cassetta/<version>` |
| `SQLITE_TMPDIR` | `/data` in the image, else the system's | Where SQLite puts the temp files of large sorts (deleted at once); a very large import needs about as much space there as the database |

Each variable can also come from a file, for example a Docker secret: add `_FILE` to the name and give the file's path. This doesn't apply
to `SQLITE_TMPDIR`, which SQLite reads itself.

**The password hash contains `$` signs.** `docker run --env-file` and Compose's `format: raw` take it as it is. Elsewhere Compose replaces what
follows a `$`: write each `$` as `$$` in `compose.yaml`, or put the hash in a file and use `CASSETTA_ADMIN_PASSWORD_HASH_FILE`.

**To change the password,** make a new hash and recreate the container with it. This ends every session. The password may have 15 to
1,024 characters. It is put into Unicode's NFC form before hashing, so an accented letter matches however your keyboard writes it.

**Sessions** last 30 days, or until 7 days pass without a request. After 5 failed sign-ins from one address, each further attempt has to
wait: 1 second at first, then twice as long each time, up to 15 minutes. There is no lockout.

## Cover art

Album covers come from the Cover Art Archive ([what is sent](usage.md#cover-art)). Settings › Cover art turns them off.

- **Outgoing connections.** Cassetta connects over HTTPS (port 443) to `api.listenbrainz.org`, and for covers to `coverartarchive.org`, `archive.org` and
  subdomains of `archive.org`, whose names change. If a firewall blocks the last three, everything else works, and entries show initials.
  Cassetta doesn't use a proxy for outgoing connections.
- **Disk space.** Covers are stored in `/data/cache/art`, at most 512 MiB. The ones not shown for the longest time go first. You can delete the
  directory at any time, also while Cassetta runs. It is in no backup: covers are fetched again.
- **A cover that changed at the archive** for the same release is fetched again only after its file is gone. Delete the directory to get it now.
- **The addresses of covers are signed,** so nobody can ask for others than the lists show. To make every address given out so far invalid, for example after
  the database got into other hands, make a new key. Cassetta can keep running; open pages show the covers again after their next refresh:

  ```bash
  docker exec cassetta /cassetta rotate-art-key
  ```

## Health checks

| Check | Healthy means |
|---|---|
| `GET /livez` | The process runs. |
| `GET /readyz` | The database answers, its schema fits this version, and the work at startup is done. 503 until then. |
| `docker ps` | The image asks `/readyz` by itself and shows `healthy`. |

Both addresses need no sign-in, so a monitor such as Uptime Kuma can use them. ListenBrainz or the Cover Art Archive being down never makes Cassetta
unhealthy.

To check the database itself, run this. It only reads, and exits with 1 if something is wrong:

```bash
docker exec cassetta /cassetta check
```

## Backups

Cassetta 0.3 and newer make backups themselves, while they run. There are two ways, with the same result:

- **In the browser:** sign in, then Settings › Data › Download a backup.
- **On the server:** this writes one to a file. Don't add `-t`: a zip can't go to a terminal, so the command refuses it.

  ```bash
  docker exec cassetta /cassetta backup > cassetta-backup.zip
  ```

A backup is a zip with your listens as they were sent, your settings and the sync history. Artists, albums, statistics and covers aren't in it: they are
worked out or fetched again after a restore.

**Keep it private.** It holds your ListenBrainz username and your whole listening history. It holds no password, no hash of one and no session, so nobody
can sign in with it. Your settings in `cassetta.env` aren't in it either: keep a copy of that file too.

A backup that takes over an hour, or that nobody reads from for a minute, is cut off, so that it can't slow Cassetta down. What was
written by then can't be restored: the command exits with 1, and a browser shows a failed download. For that a reverse proxy must speak HTTP/1.1 to
Cassetta, as the ones in this guide do: over HTTP/1.0 a download that was cut off looks complete. A restore refuses it all the same.

### A backup every night

Save this as `cassetta-backup.sh`, make it executable (`chmod +x cassetta-backup.sh`) and run it once by hand. It gives a file its final name only when the
backup is complete. Then it deletes backups older than 30 days, and it never does that after a failure:

```bash
#!/bin/sh
set -eu
umask 077
dir="$HOME/cassetta-backups"
mkdir -p "$dir"
file="$dir/cassetta-$(date +%Y%m%d-%H%M%S).zip"
trap 'rm -f "$file.part"' EXIT
docker exec cassetta /cassetta backup > "$file.part"
mv "$file.part" "$file"
find "$dir" -name 'cassetta-*.zip' -mtime +30 -delete
```

This line in `crontab -e` runs it at 4:15 every night. The user needs the right to use Docker:

```text
15 4 * * * $HOME/cassetta-backup.sh
```

Cron mails what goes wrong, if the server can send mail. Copy the backups to another machine as well: they don't help if the server's disk fails.

### Copying the database instead

You can also copy the database itself, but only **with Cassetta stopped**: `docker stop cassetta`, step 2 of [Upgrading](#upgrading), then
`docker start cassetta`. A copy made while it runs can be useless.

The copy holds everything but the stored covers, which are fetched again: your listens, settings and sessions. Keep it as private as the server. To put one back, follow steps 2 to 4
of [Going back to an older version](#going-back-to-an-older-version), with Cassetta stopped and removed. This also works on a new server, whose volume is
still empty. In step 3, start the version the copy is from or a newer one.

## Restoring a backup

A restore **replaces everything**: the account, the listens, the settings and the sync history. You stay signed in, and the admin password doesn't change.

- **Over existing data:** Settings › Data › Restore a backup. You type "replace" to confirm.
- **On a new server, or with an empty volume:** sign in, and choose "Restore a backup" on the setup page, instead of entering a username.

The backup may come from the same version of Cassetta or an older one. One from a newer version may be refused: update Cassetta first. Everything is checked
before anything is replaced. If the backup is damaged, or the server stops meanwhile, your data stays as it was. A million listens take a few minutes, and
until the end the pages show the old data.

**Disk space.** A restore needs **up to four times the database's size free**, on the disk that has the volume. With less it is refused before anything
changes, and says so. It uses about three times the size while it runs, for the new database, a copy of the old one and SQLite's log. The rest is
reserve, because the new size is only estimated at first. Afterwards the copy of the old database stays, so once its size remains in use.

For example, 1 million listens are a database of about 550 MB: a restore uses about 1.6 GB, and 2.2 GB should be free. If the backup is much larger than what is there
now, go by the size the restored database will have. This shows the size of yours and what is free:

```bash
docker run --rm -v cassetta-data:/data:ro busybox sh -c 'ls -lh /data/cassetta.db; df -h /data'
```

### Undoing a restore

The database that a restore replaced stays on the volume as `/data/before-restore.db`, until the next restore replaces it. When there was no account yet, there is
nothing to keep, and a file from an earlier restore stays as it was. So check that its time is that of the restore you want to undo:

```bash
docker run --rm -v cassetta-data:/data:ro busybox ls -l /data/before-restore.db
```

To put it back:

1. Stop and remove the container:

   ```bash
   docker stop cassetta
   docker rm cassetta
   ```

2. Move the restored database aside and put the old one in its place. Go on only if the last line says `restore undone`:

   ```bash
   docker run --rm -v cassetta-data:/data busybox sh -c '
     test -s /data/before-restore.db || exit 1
     aside=/data/cassetta-restored-$(date +%Y%m%d-%H%M%S)
     mkdir "$aside" && mv /data/cassetta.db* "$aside/" &&
     mv /data/before-restore.db /data/cassetta.db &&
     chown 65532:65532 /data/cassetta.db &&
     echo "restore undone"'
   ```

3. Start Cassetta again, as you did before (`docker run …` or `docker compose up -d`).
4. When everything is back, delete the restored database:

   ```bash
   docker run --rm -v cassetta-data:/data busybox sh -c 'rm -r /data/cassetta-restored-*'
   ```

**Once the restored data looks right, you can delete `before-restore.db`,** also while Cassetta runs. Until then keep it as private as the database: it holds the
same data, sessions included.

```bash
docker run --rm -v cassetta-data:/data busybox rm /data/before-restore.db
```

## Starting over with an empty database

For example to use Cassetta with another ListenBrainz user. The listens and all settings start from nothing; the admin password stays, because it is in `cassetta.env`.
The old database stays on the volume until you delete it.

1. [Download a backup](#backups), if you may want the data again.
2. Stop Cassetta: `docker stop cassetta`.
3. Move the database aside. Go on only if the last line says `moved aside`:

   ```bash
   docker run --rm -v cassetta-data:/data busybox sh -c '
     old=/data/cassetta-old-$(date +%Y%m%d-%H%M%S)
     mkdir "$old" && mv /data/cassetta.db* "$old/" && echo "moved aside"'
   ```

4. Start Cassetta again: `docker start cassetta`. It makes an empty database. Sign in, and the setup page asks for the username.
5. Once you don't need the old database any more, delete it, and `before-restore.db` too if there is one. Both hold all your listens:

   ```bash
   docker run --rm -v cassetta-data:/data busybox sh -c 'rm -rf /data/cassetta-old-* /data/before-restore.db'
   ```

## Upgrading

A new version may change the database's schema. It does so by itself when it starts, and there is no way back other than
the data from before. So **copy the database first, with Cassetta stopped**. From 0.3 on, a [backup](#backups) you downloaded before the upgrade does
too, and Cassetta needs no stop for it; going back then takes longer, and everybody has to sign in again. To upgrade from 0.2 or older you need the copy:

1. Keep the version that runs now under a second name, so that you can go back. Then get the new one and stop Cassetta. Read the
   [changelog](../CHANGELOG.md) first. With Compose, look at the `image:` line in `compose.yaml`: if it names an older minor version, such as `0.5`, change it to
   `ghcr.io/tilnp/cassetta:0.6`, or step 3 starts the old version again. If you build the image yourself, run `git pull` and `docker build -t cassetta .`
   instead of `docker pull`:

   ```bash
   docker tag "$(docker inspect -f '{{.Image}}' cassetta)" cassetta:before
   docker pull ghcr.io/tilnp/cassetta:0.6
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

3. Start the new version on the same volume, with the same settings as before. With Compose, run
   `docker compose up -d` instead; if you went back before, change `image: cassetta:before` back to
   `image: ghcr.io/tilnp/cassetta:0.6` first.

   ```bash
   docker rm cassetta
   docker run -d --name cassetta --restart unless-stopped -p 127.0.0.1:8080:8080 \
     -v cassetta-data:/data --env-file cassetta.env ghcr.io/tilnp/cassetta:0.6
   ```

4. Check that it is ready: `docker ps` shows the container as `healthy`, and this prints the new version:

   ```bash
   docker exec cassetta /cassetta version
   ```

Keep the copy until you are sure that you stay on the new version.

## Going back to an older version

An older version refuses to start on a database that a newer one has changed, before it writes anything. The container
exits with code 1 (under a restart policy it restarts in a loop), and `docker logs cassetta` shows one error that names
both schema versions:

```text
the database's schema version (6) is newer than the latest this version of Cassetta knows (5): run a version that knows it, or restore a copy of the database made before the upgrade
```

No setting overrides this. Either run the newer version again, or go back in one of two ways:

- **With the copy of the database** from before the upgrade: the steps below. For 0.2 and older this is the only way to the data
  from before, because they can't restore a backup. From 0.6 to 0.5, 0.4 or 0.3, from 0.5 to 0.4, from 0.4 to 0.3, and from 0.3.0 to 0.2.0, you can also keep the current data: both use the same schema, so do only steps 1 and 3. What
  the older version doesn't know is kept for when you upgrade again. If you haven't saved the guest access on 0.6, the older version's API answers guests the calendar periods you allowed before. 0.4 shows every card of Rewind, also those you switched off on 0.5 or 0.6, to guests within the guest access. On 0.3
  guests see what they saw there before.
- **With a backup,** if the older version is 0.3 or newer: do step 1. In step 2 run the command below instead, which only moves the newer database aside. Do step 3, then open
  Cassetta, sign in, and choose "Restore a backup" on the setup page. Use a backup made before the upgrade: the older version may refuse one that
  the newer version made. 0.5 restores those of 0.6. 0.4 refuses every backup made by 0.5 or newer, and 0.3 every one made by 0.4 or newer. Step 4 is the same.

  ```bash
  docker run --rm -v cassetta-data:/data busybox sh -c '
    newer=/data/cassetta-newer-$(date +%Y%m%d-%H%M%S)
    mkdir "$newer" && mv /data/cassetta.db* "$newer/" && echo "moved aside"'
  ```

The steps:

1. Stop and remove the container:

   ```bash
   docker stop cassetta
   docker rm cassetta
   ```

2. Replace the database with the copy. In a new shell, first set `backup` to the path of the directory from the upgrade. The
   command moves the newer database aside, into a directory `cassetta-newer-` with the time on the volume, with its `-wal` and `-shm` files: a `-wal`
   file left from the newer database must never be next to the older one. Go on only if the last line says
   `copy restored`.

   ```bash
   docker run --rm -v cassetta-data:/data -v "$backup":/backup:ro busybox sh -c '
     newer=/data/cassetta-newer-$(date +%Y%m%d-%H%M%S)
     test -s /backup/cassetta.db && mkdir "$newer" &&
     if ls /data/cassetta.db* >/dev/null 2>&1; then mv /data/cassetta.db* "$newer/"; fi &&
     cp -a /backup/cassetta.db* /data/ &&
     chown 65532:65532 /data /data/cassetta.db* &&
     echo "copy restored"'
   ```

3. Start the old version (with Compose, change `image: ghcr.io/tilnp/cassetta:0.6` to `image: cassetta:before` and run `docker compose up -d` instead):

   ```bash
   docker run -d --name cassetta --restart unless-stopped -p 127.0.0.1:8080:8080 \
     -v cassetta-data:/data --env-file cassetta.env cassetta:before
   ```

4. Once `docker ps` shows it as `healthy` and your statistics are there, delete the newer database:

   ```bash
   docker run --rm -v cassetta-data:/data busybox sh -c 'rm -r /data/cassetta-newer-*'
   ```

Everything since the copy or the backup is gone: settings go back to what they were, and listens stored since then are missing until the
next sync with ListenBrainz or an import brings them back. With the copy, sign-ins from before it count again, also one you have signed
out of since; to end them all, change the admin password.
