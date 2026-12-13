# Casdoor organization sync

FilexNAS can periodically import users, groups and direct memberships from one
Casdoor organization into one local identity realm. The existing Casdoor ↔ WeCom
organization feed remains responsible for populating Casdoor. This feature does
not call WeCom or change that feed, and cannot import people absent from Casdoor.

## Configure the independent module

Open **Admin → User and group sync**. This module has its own Casdoor directory
application credentials. It never reads or changes the login configuration in
**Auth providers**, including the `auth.oidc.*` database settings.

1. Enter the Casdoor HTTPS server URL, the organization's unique **Name** (not
   its display name), and a dedicated application's **Client ID / Client Secret**.
   Grant that application read access to this organization's users and groups.
2. Select the destination FilexNAS organization and an interval of 60-86400
   seconds (default 300).
3. **Test connection** reads and validates the full directory, returning only
   counts. It does not save settings, bind a source or import accounts/groups.
4. Save with automatic sync disabled to keep a draft, or enable it and save.
   Changes apply without restart. The first automatic run follows the configured
   interval; **Sync now** can run immediately after saving. Enabled configuration
   resumes automatically when the server restarts.
5. Disable automatic sync and save to pause both scheduled and manual runs.
   Existing users, groups, memberships, permissions and files are retained.

For a private HTTPS certificate, operators can set `FILEX_ORG_SYNC_CA_FILE`
(or `org_sync_ca_file` in YAML) to a PEM CA file and restart. The web form cannot
read arbitrary server paths; certificate and hostname verification remain enabled.

The server needs `FILEX_SECRET_KEY` to save UI configuration. The complete
directory configuration is encrypted at rest using the existing AES-GCM
secret-box implementation; plaintext secrets are not returned through APIs.
Back up this key separately from the database. A blank secret retains the saved
secret only when the server URL and Client ID are unchanged. Changing either
requires entering the application secret again.

Once a source has run, its URL, organization and destination are bound. Changing
these requires a separate migration; credentials and interval remain editable.
A failed read may also reserve the source so it cannot silently claim a different
directory on retry. Only platform administrators may read or change these
instance-wide settings in multi-tenant mode. Configuration changes, connection
tests and sync runs are serialized; a conflicting operation returns 409.

The module imports directory identities; it does not configure a login method.
If imported users should sign in with OIDC, configure login separately. To reuse
their exact identities, its token issuer and subject must match the directory's
issuer URL and Casdoor user ID in the same local organization. No email merge or
automatic cross-organization account transfer occurs.

### Operator-owned file configuration

Existing full configuration files remain supported. Set `FILEX_ORG_SYNC_CONFIG`
to an absolute path to a private regular JSON file (mode `0600`), outside Git and
storage roots. Supply `issuer`, `organization`, `provider_id`, `client_id`,
`client_secret` and `interval_seconds`. The numeric provider ID is the destination
local organization. Optional `ca_file` adds a private PEM CA; TLS verification is
never disabled. The file takes precedence over UI settings and the page displays
it read-only. File changes require restart.

The previous short-file format that omitted credentials to reuse OIDC is no longer
supported. Add dedicated directory credentials, or remove the file setting and
configure the independent module. No credentials are automatically copied from
login configuration.

Each run has a two-minute deadline. Only one run executes at a time per process;
this implementation targets the existing single-instance deployment. Requests to
Casdoor use GET and HTTP Basic authorization; credentials never enter URLs.
All HTTP redirects are refused. The status panel shows the latest attempt,
successful counts and safe errors; it is not a full run-history screen.

## Identity and lifecycle rules

- Casdoor `user.id` is the OIDC subject; existing exact issuer+subject bindings
  are reused. No email/name matching or transfer between tenants. New accounts
  are ordinary users, without a local password. Local permissions are unchanged.
- The Casdoor group `owner/name` is its identifier; `displayName` is its editable
  label. Change the display name to rename a group while retaining its grants.
  Changing the identifier is treated as a new group, with the old one retained
  for review. Name collisions (including a manual group) roll back the whole run.
- Only `source=casdoor` groups and relationships owned by this source are changed.
  Manual project groups, their members, personal grants, group grants and file
  data are retained. Managed group editing/membership changes are refused by the
  existing backend gate and the UI shows them read-only. File permissions may
  still be assigned to a managed group through the usual file permissions UI.
- Groups are flat. Direct `user.groups` memberships are used, not inherited
  membership inferred from the department hierarchy. Moving a present user
  replaces their managed memberships in the groups present in the snapshot.
- Explicit `isForbidden=true` or `isDeleted=true` disables a non-admin account and
  deletes its browser sessions and API/desktop bearer tokens transactionally.
  Current account-enabled checks also protect the other protocol entrances.
  Files and grants remain. Active source users never automatically re-enable a
  disabled local account; an administrator must review reactivation.
- FilexNAS administrator accounts are protected from directory edits/disablement
  and counted for review. Casdoor administrator roles are never copied to FilexNAS.
- Missing users/groups are retained and counted as warnings. Absence is not proof
  of departure: the upstream scope or permissions may have shrunk. Verify the
  source and explicitly disable departed users in Casdoor or FilexNAS; do not
  delete all accounts to recover a failed feed. A zero-user snapshot is rejected.

## Consistency and diagnostics

The connector requests the complete non-paginated `get-users` and `get-groups`
organization endpoints twice. Both normalized results must agree; missing
membership fields, duplicate identities, cross-organization records, dangling
group references, missing lifecycle flags, malformed responses, HTTP/API errors,
and oversized responses are rejected before applying anything. Limits: 20 MiB
per response, 10,000 users/groups per snapshot. Two reads detect ordinary
concurrent changes; Casdoor has no snapshot revision token, so they do not provide
a distributed transaction or prove that Casdoor itself has a complete WeCom feed.

Changes, identity bindings and a summary audit with before/after changes commit in
one SQL transaction. Name/identity conflicts, database failures and audit failures
roll back the entire run. Durable status survives restart; failed runs preserve
the last successful counts/time. Raw upstream responses/errors are never returned
or logged by this integration. Status is the latest attempt, not a full run-history
screen; successful runs appear as `organization.synced` in the audit log.

Migrations `00046_org_sync.sql` are supplied for SQLite, PostgreSQL and MySQL.
SQLite is tested locally; the other engines require their existing test DSNs.
Back up the database consistently before upgrading. Disabling sync does not erase
previously synchronized users/groups. Migration rollback drops tracking tables,
not accounts/groups; restore a matching database backup when reverting a rollout.

API: `GET /api/admin/org-sync`, `POST /api/admin/org-sync/run` (no body);
`GET /api/admin/org-sync/config`, `PUT /api/admin/org-sync/config`,
`POST /api/admin/org-sync/test`. The latter two accept `issuer`, `organization`,
`provider_id`, `client_id`, optional `client_secret`, `interval_seconds` and
`enabled`. Unknown fields are rejected; file paths and CA files cannot be supplied
through the web API.
Error codes: `upstream_unavailable`, `invalid_snapshot`,
`identity_or_group_conflict`, `apply_failed`, `status_write_failed`;
concurrent execution returns 409 `sync_running`.

Contract references: [Casdoor public API](https://casdoor.org/docs/basic/public-api/),
[JWT subject construction](https://github.com/casdoor/casdoor/blob/master/object/token_jwt.go),
[group identifiers and memberships](https://github.com/casdoor/casdoor/blob/master/object/group.go).
Verify these contracts against the deployed Casdoor version during live acceptance.

### 登录认证与目录同步分开管理

“身份认证提供方 → OIDC”仅展示和管理登录相关设置。用户与用户组同步
位于独立菜单，使用独立目录应用凭据，不读取或覆盖 OIDC 的保存值或启动值。

## Organization hierarchy

The sync now retains Casdoor `parentId` in a separate hierarchy table. Descendant
members inherit ancestor folder grants only, never administrator status or system
roles. Direct membership stays unchanged. See [rules and migrations](FILEXNAS-GROUP-HIERARCHY.md).
