-- +goose Up
-- Invite purpose redeems user_activation invitations in the login flow
-- (ADR 086 amendment).
ALTER TYPE zitadel_nextgen.flow_definition_purposes ADD VALUE IF NOT EXISTS 'invite';

-- +goose Down
-- Postgres cannot drop a single enum label; recreate the type without invite.
-- Strip invite from both the enum[] column and the JSONB definition so a
-- previous binary can decode rolled-back rows. Also drop on_success values
-- and purpose transitions the previous binary cannot parse.
UPDATE zitadel_nextgen.flow_definitions
SET
    purposes = array_remove(purposes, 'invite'::zitadel_nextgen.flow_definition_purposes),
    definition = (
        SELECT jsonb_set(
            definition #- '{purposes,invite}',
            '{steps}',
            COALESCE((
                SELECT jsonb_agg(cleaned ORDER BY ord)
                FROM (
                    SELECT
                        ord,
                        (
                            CASE
                                WHEN step->>'on_success' = 'reset_credential' THEN step - 'on_success'
                                ELSE step
                            END
                        ) || CASE
                            WHEN step ? 'transitions' THEN jsonb_build_object(
                                'transitions',
                                COALESCE((
                                    SELECT jsonb_object_agg(key, value)
                                    FROM jsonb_each(step->'transitions') AS t(key, value)
                                    WHERE value->>'purpose' IS DISTINCT FROM 'invite'
                                ), '{}'::jsonb)
                            )
                            ELSE '{}'::jsonb
                        END
                        AS cleaned
                    FROM jsonb_array_elements(COALESCE(definition->'steps', '[]'::jsonb))
                        WITH ORDINALITY AS steps(step, ord)
                ) AS cleaned_steps
            ), '[]'::jsonb)
        )
    )
WHERE 'invite'::zitadel_nextgen.flow_definition_purposes = ANY (purposes)
   OR definition->'purposes' ? 'invite'
   OR EXISTS (
        SELECT 1
        FROM jsonb_array_elements(COALESCE(definition->'steps', '[]'::jsonb)) AS step
        WHERE step->>'on_success' = 'reset_credential'
           OR EXISTS (
                SELECT 1
                FROM jsonb_each(COALESCE(step->'transitions', '{}'::jsonb)) AS t(key, value)
                WHERE value->>'purpose' = 'invite'
           )
   );

ALTER TYPE zitadel_nextgen.flow_definition_purposes RENAME TO flow_definition_purposes_old;

CREATE TYPE zitadel_nextgen.flow_definition_purposes AS ENUM (
    'login'
    , 'register'
    , 'recovery'
    , 'profiling'
    , 'reauth'
    , 'link_account'
);

ALTER TABLE zitadel_nextgen.flow_definitions
    ALTER COLUMN purposes TYPE zitadel_nextgen.flow_definition_purposes[]
    USING purposes::text[]::zitadel_nextgen.flow_definition_purposes[];

DROP TYPE zitadel_nextgen.flow_definition_purposes_old;
