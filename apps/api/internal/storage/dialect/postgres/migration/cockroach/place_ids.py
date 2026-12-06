"""Multi-region schema where data follows the user (CockroachDB POC).

Writes one SQL script that creates the whole schema in a single transaction:

  - Per-user tables are REGIONAL BY ROW AS home_region. home_region is a
    computed column: the region code that idgen puts into every generated ID
    (idgen.ULID.SetRegion), read from the row's project_id. project_id leads
    every primary key and every lookup, so CockroachDB knows the region from
    the key: a lookup goes to one region, and an insert checks its primary
    key, unique indexes and foreign keys in that region alone.
  - Configuration tables are GLOBAL: read locally everywhere, slow to write.
  - unique_attribute_claims holds every unique attribute value, hashed,
    with its user. Its primary key enforces uniqueness, so the regional
    unique index on user_attributes becomes a plain one. It is regional by
    project, like the users it names: uniqueness is per project, so the
    check stays in the project's home region, and hashed emails stay in its
    super region. A trigger on user_attributes keeps it.

  python3 place_ids.py <dir with baseline.sql and regional.sql> <out.sql> \\
      E=europe-west1,N=us-east1,W=us-west1 [--plain]

The first region is the database's primary region: rows whose owner column
holds no known code (an ID supplied from outside) live there.

With --plain the script holds the statements alone, without the transaction
around them, for migrateCockroach to run. baseline_regional.sql is made so,
with placeholders for the region names that the migration fills in:

  python3 place_ids.py . baseline_regional.sql \\
      E=@E@,D=@D@,K=@K@,N=@N@,H=@H@,W=@W@,A=@A@,M=@M@,J=@J@ --plain
"""
import re
import sys

# The column each regional table takes its region from. A row lives in its
# project's region (region.Place mints every id there), and project_id leads
# every primary key and every lookup, so CockroachDB derives the region from
# the project alone: unique checks, foreign key checks and cascades, and
# lookups by any secondary column stay in one region.
SOURCE = {t: 'project_id' for t in (
    'auth_attempts', 'auth_requests', 'checks', 'claim_challenges',
    'consents', 'events',
    'idp_identity_links', 'invitations', 'refresh_grants', 'search_entries',
    'sessions', 'signup_challenges', 'signup_limits', 'team_memberships',
    'tokens', 'user_agents', 'user_attributes', 'user_passkeys',
    'user_passwords', 'user_recovery_codes', 'user_totp', 'users',
    'authz_assignments', 'authz_membership_edges',
    'application_idempotency_keys',
)}
# A resource scope entry is what finds a resource's project, often by the
# resource's id alone, but it lives with the project too: a schema's id is
# its `$id`, which carries no region code, and placed by it every project's
# schemas landed in the ELSE region. The server names the region of an id
# that carries one in its lookups by id alone (resource_scope_index.go).
SOURCE['resource_scope_index'] = 'project_id'
# A project's configuration lives in its project's region: every statement
# on these tables names the project, and their keys, unique indexes and
# foreign keys all lead with project_id, so a write commits in tens of
# milliseconds instead of waiting out a GLOBAL commit (about half a second).
CONFIG = ('variables', 'variable_sets', 'releases', 'deployments',
          'deployment_origins', 'deployment_variable_sets', 'policies',
          'policy_revisions')
for t in CONFIG:
    SOURCE[t] = 'project_id'
# Authorization is read on every request by columns that do not hold the
# row's region (a team's assignments, the edges into a team), so these rows
# are GLOBAL: read locally in every region, written rarely.
AUTHZ_GLOBAL = ('authz_assignments', 'authz_membership_edges')

CLAIMS = '''CREATE TABLE zitadel_nextgen.unique_attribute_claims (
    project_id text NOT NULL,
    key text NOT NULL,
    value_hash bytea NOT NULL,
    unique_team_id text NOT NULL,
    user_id text NOT NULL,
    @HOME@,
    CONSTRAINT unique_attribute_claims_pkey PRIMARY KEY (project_id, key, value_hash, unique_team_id)
) LOCALITY REGIONAL BY ROW AS home_region;'''

CLAIMS_FN = '''CREATE OR REPLACE FUNCTION zitadel_nextgen.sync_unique_attribute_claims() RETURNS TRIGGER LANGUAGE PLpgSQL AS $$
BEGIN
  IF TG_OP = 'UPDATE' AND (OLD).value_hash IS NOT DISTINCT FROM (NEW).value_hash
     AND (OLD).unique_team_id IS NOT DISTINCT FROM (NEW).unique_team_id THEN
    RETURN NULL;
  END IF;
  IF TG_OP IN ('UPDATE', 'DELETE') AND (OLD).value_hash IS NOT NULL THEN
    DELETE FROM zitadel_nextgen.unique_attribute_claims
    WHERE project_id = (OLD).project_id AND key = (OLD).key
      AND value_hash = (OLD).value_hash AND unique_team_id = (OLD).unique_team_id
      AND user_id = (OLD).user_id;
  END IF;
  IF TG_OP IN ('INSERT', 'UPDATE') AND (NEW).value_hash IS NOT NULL THEN
    INSERT INTO zitadel_nextgen.unique_attribute_claims (project_id, key, value_hash, unique_team_id, user_id)
    VALUES ((NEW).project_id, (NEW).key, (NEW).value_hash, (NEW).unique_team_id, (NEW).user_id);
  END IF;
  RETURN NULL;
END
$$;'''

CLAIMS_TRIGGER = '''CREATE TRIGGER user_attributes_unique_claims AFTER INSERT OR UPDATE OR DELETE ON zitadel_nextgen.user_attributes FOR EACH ROW EXECUTE FUNCTION zitadel_nextgen.sync_unique_attribute_claims();'''


def region_expr(col, regions):
    # A generated ID ends in a 26-character ULID; its 11th character is the
    # region code.
    whens = ' '.join(f"WHEN '{code}' THEN '{region}'" for code, region in regions[1:])
    return (f"CASE substr({col}, length({col}) - 15, 1) {whens} ELSE '{regions[0][1]}' END"
            "::public.crdb_internal_region")


def inline_pks(b):
    pks = {}

    def grab(m):
        pks[m.group(1)] = m.group(2)
        return ''
    b = re.sub(r'ALTER TABLE ONLY zitadel_nextgen\.(\w+)\n    ADD (CONSTRAINT \w+ PRIMARY KEY \([^)]*\));\n', grab, b)

    def put(m):
        t = m.group(1)
        if t not in pks:
            return m.group(0)
        return f'CREATE TABLE zitadel_nextgen.{t} ({m.group(2)},\n    {pks[t]}\n);'
    return re.sub(r'CREATE TABLE zitadel_nextgen\.(\w+) \((.*?)\n\);', put, b, flags=re.S)


def add_locality(b, rbr, glob, regions):
    def loc(m):
        t, body = m.group(1), m.group(2)
        if t in rbr:
            body += (f",\n    home_region public.crdb_internal_region NOT NULL AS ({region_expr(SOURCE[t], regions)}) STORED")
            suffix = ' LOCALITY REGIONAL BY ROW AS home_region'
        else:
            suffix = ' LOCALITY GLOBAL' if t in glob else ''
        return f'CREATE TABLE zitadel_nextgen.{t} ({body}\n){suffix};'
    return re.sub(r'CREATE TABLE zitadel_nextgen\.(\w+) \((.*?)\n\);', loc, b, flags=re.S)


def split(s):
    out, buf, in_dollar = [], [], False
    for line in s.split('\n'):
        if not in_dollar and line.startswith('--'):
            continue
        buf.append(line)
        if line.count('$$') % 2 == 1:
            in_dollar = not in_dollar
        if not in_dollar and line.rstrip().endswith(';'):
            t = '\n'.join(buf).strip()
            buf = []
            if t:
                out.append(t)
    return out


def main():
    src, out, spec = sys.argv[1], sys.argv[2], sys.argv[3]
    plain = '--plain' in sys.argv[4:]
    regions = [tuple(p.split('=', 1)) for p in spec.split(',')]
    b = open(src + '/baseline.sql').read()
    r = open(src + '/regional.sql').read()
    rbr = set(re.findall(r'ALTER TABLE zitadel_nextgen\.(\w+) SET LOCALITY REGIONAL BY ROW', r)) | {'resource_scope_index'}
    glob = set(re.findall(r'ALTER TABLE zitadel_nextgen\.(\w+) SET LOCALITY GLOBAL', r)) - rbr
    rbr = (rbr - set(AUTHZ_GLOBAL)) | set(CONFIG)
    glob = (glob | set(AUTHZ_GLOBAL)) - rbr
    missing = rbr - set(SOURCE)
    if missing:
        sys.exit(f'no region source column for {sorted(missing)}')
    b = inline_pks(b)
    b = add_locality(b, rbr, glob, regions)
    b = b.replace('CREATE UNIQUE INDEX idx_user_attributes_unique ', 'CREATE INDEX idx_user_attributes_unique ')
    # A session's token ID is minted, unique by construction; a unique index
    # would check every region each time a session gets a token.
    b = b.replace('CREATE UNIQUE INDEX idx_sessions_token ', 'CREATE INDEX idx_sessions_token ')
    # claim_challenges' region comes from project_id, so the key leads with
    # it; keyed by id alone, every insert checked the id in every region.
    b = b.replace('CONSTRAINT claim_challenges_pkey PRIMARY KEY (id)',
                  'CONSTRAINT claim_challenges_pkey PRIMARY KEY (project_id, id)')
    # An invitation is found by its token alone, from any project. The token
    # is 16 random bytes, so its uniqueness is not checked in every region.
    b = b.replace('CREATE UNIQUE INDEX uq_invitations_token_hash ON zitadel_nextgen.invitations USING btree (token_hash);',
                  'CREATE UNIQUE INDEX uq_invitations_token_hash ON zitadel_nextgen.invitations USING btree (token_hash) WITH (skip_unique_checks = true);')
    stmts = split(b)
    body = [s for s in stmts if not s.startswith('CREATE TRIGGER')] + [CLAIMS.replace('@HOME@', f"home_region public.crdb_internal_region NOT NULL AS ({region_expr('project_id', regions)}) STORED")]
    post = [s for s in stmts if s.startswith('CREATE TRIGGER')] + [CLAIMS_FN, CLAIMS_TRIGGER]
    with open(out, 'w') as f:
        if plain:
            f.write('-- Generated by place_ids.py. Do not edit.\n' + '\n'.join(body + post) + '\n')
        else:
            f.write('SET autocommit_before_ddl = false;\nBEGIN;\n' + '\n'.join(body) + '\nCOMMIT;\n' + '\n'.join(post) + '\n')
    print(f'{len(rbr)} regional by row, {len(glob)} global, {len(body)} statements, {len(post)} after commit')


main()
