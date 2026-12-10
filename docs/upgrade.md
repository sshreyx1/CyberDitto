# Upgrading

CyberDitto uses semantic versioning. Within a major version an upgrade is:
take a backup, change the version, restart. The `migrate` service applies
database migrations before the new API starts.

```sh
dc() { docker compose -f deploy/compose/selfhost.yml --env-file deploy/compose/selfhost.env "$@"; }
```

## Steps

1. **Read the release notes** for every version between yours and the
   target. Anything that needs action is listed under "Upgrade notes".
2. **Back up** ([backup-restore.md](backup-restore.md)). The backup is
   your undo: migrations move the schema forward only during an upgrade.
3. **Verify the new images** ([releases.md](releases.md)).
4. **Update the deployment files** if the release changed them
   (`git pull` and check out the release tag, or download `deploy/` from the
   release).
5. **Set the version** in `deploy/compose/selfhost.env`:

   ```sh
   CD_VERSION=2.1.0
   ```

6. **Pull and restart**:

   ```sh
   dc pull
   dc up -d
   dc logs migrate      # "migrate ok"
   dc ps                # api, web, caddy healthy
   ```

**Upgrading from a release without snapshot encryption:** add
`CD_SNAPSHOT_KEYS` to `selfhost.env` first (see
[deploy.md](deploy.md#snapshot-encryption-key)); the API will not start
without it. The `migrate` service then encrypts the existing snapshots
(`encrypt-snapshots`). Rolling back past that release needs
`cyberditto-migrate decrypt-snapshots` before `down`.

Sessions survive an upgrade. Plan upgrades between emulation runs: a run
that was in progress when the API stopped still shows as running
afterwards. Press **Abort** on it; that reverts its twin and records it as
"aborted (run was orphaned by a restart)".

## Rolling back

If the new version misbehaves:

1. Set `CD_VERSION` back to the previous version.
2. If the release added migrations, restore the backup you took in step 2
   (the old API does not know the new columns). Without new migrations,
   just restart.
3. `dc up -d`.

Rolling the schema back with `cyberditto-migrate down` is possible one
migration at a time, but restoring the backup is simpler and safer.

## The lab image

The `lab` image carries labd and the in-guest agent. A new agent reaches
twins through the guest-tools CD that labd attaches to every twin, and is
installed at the twin's next boot; the golden image
itself does not need rebuilding unless the release notes say so (for
example, a change to `deploy/lab/unattend/`).

## Major versions

A major version may change configuration names or need a data migration
step that is not automatic. Its release notes will have a dedicated
section. Upgrade one major version at a time.
