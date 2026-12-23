# Deploying Cassetta

This page covers upgrading and going back. How to run the image and its settings are in the [README](../README.md#running).

The commands assume the README's example: a container `cassetta` and a volume `cassetta-data` mounted at `/data`. Use your
own names, and a tag per version (`cassetta:v0.1.0`), so that the old image is still there if you need it. For a
bind-mounted host directory, put its path in place of `cassetta-data`. The image has no shell, so a small helper container
(`busybox`) copies the files.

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
