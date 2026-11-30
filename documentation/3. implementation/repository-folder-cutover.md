# Cutting over to repository folders

From mwanachama-backend-git v0.2.0 a repository is a folder (`repo.db` plus numbered objects and history files) instead of one `.db` file. The old build cannot read a folder and the new build cannot read an old file, so the upgrade and the conversion happen in one stop of the hub. Conversion itself is described in the module's `documentation/3. implementation/repository-conversion.md`.

## The command

`code/wakala-api/cmd/repoconvert` converts every old file of every Instance through the hub's own repository catalog, so each converted folder is registered where the hub looks for it.

| Flag | Default | Meaning |
|------|---------|---------|
| `-folder` | `GIT_REPOSITORY_FOLDER` | The repositories folder; each Instance has its own subfolder |
| `-database-url` | `DATABASE_URL` | The hub's Postgres database |
| `-sqlite-path` | `WAKALA_SQLITE_PATH` | The hub's SQLite database when there is no Postgres one |
| `-dry-run` | off | List what would be converted and change nothing |

Each line of output starts with what happened: `converted`, `would convert`, `refused` (already a folder; the folder and the old file are kept), `already a folder`, `left alone` (a file no catalog entry names, or a copy of one), or `failed`. The last line counts them. The exit code is 1 when anything failed.

The old file is never changed or removed. Deleting old files is a separate decision once the new build has run cleanly.

## Steps

1. Stop the hub.
2. Back up the repositories folder and the hub database, together.
3. Build the new hub and its `repoconvert` from the same commit.
4. Run `repoconvert -dry-run` with the hub's environment. Every repository should read `would convert`; deal with any `failed` or `would be refused` line before going on.
5. Run `repoconvert`. Running it again is safe: a converted repository is refused and its folder kept.
6. Start the new build and open a few repositories.

## Rollback

Restore the backup of step 2 (folder and database together) and start the old build. Restoring only one of the two leaves catalog entries naming folders the old build cannot read.
