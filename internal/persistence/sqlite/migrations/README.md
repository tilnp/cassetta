# Migrations

goose SQL migrations, embedded in the binary and applied by `cassetta serve` at startup (ADR-0003). Files are named
`NNNNN_description.sql` with `-- +goose Up` and `-- +goose Down` sections. Never edit a released migration: add a new
one. Migration `00001_init.sql` (M3) creates the iteration-1 tables of [docs/schema.md](../../../../docs/schema.md);
`00002_import_progress.sql` (M5) adds `import_jobs.total`; `00003_listens_track_credit.sql` (M7) puts `credit_id` right
after `track_id` in the `listens_track` index; `00004_stale_entities.sql` adds the recount queue `stale_entities`;
`00005_artist_indexes.sql` indexes the columns that name an artist; `00006_covers.sql` (M12) adds the cover tables.
