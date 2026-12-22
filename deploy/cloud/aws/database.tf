resource "aws_db_subnet_group" "trial" {
  name       = local.name
  subnet_ids = aws_subnet.private[*].id
}

# The passwords exist only while an apply runs: the cluster and the secret
# take them as write-only values, so the state holds neither. Raise
# secrets_version to replace all of them at once. The master key changes with
# it, so the databases have to be dropped then.
locals {
  secrets_version = 1
}

ephemeral "random_password" "generated" {
  for_each = toset(["database", "master_key", "admin"])
  length   = 32
  special  = false
}

# One writer that pauses while nothing is connected. The launcher creates a
# database per branch on it, as on the previews' Cloud SQL instance, acting
# as `postgres`.
resource "aws_rds_cluster" "trial" {
  cluster_identifier         = local.name
  engine                     = "aurora-postgresql"
  engine_version             = "18.7"
  master_username            = "postgres"
  master_password_wo         = ephemeral.random_password.generated["database"].result
  master_password_wo_version = local.secrets_version
  db_subnet_group_name       = aws_db_subnet_group.trial.name
  vpc_security_group_ids     = [aws_security_group.database.id]
  storage_encrypted          = true
  skip_final_snapshot        = true
  apply_immediately          = true

  serverlessv2_scaling_configuration {
    min_capacity             = 0
    max_capacity             = 2
    seconds_until_auto_pause = 300
  }
}

resource "aws_rds_cluster_instance" "trial" {
  identifier         = local.name
  cluster_identifier = aws_rds_cluster.trial.id
  engine             = aws_rds_cluster.trial.engine
  engine_version     = aws_rds_cluster.trial.engine_version
  instance_class     = "db.serverless"
}

resource "aws_secretsmanager_secret" "server" {
  name                    = "${local.name}/server"
  recovery_window_in_days = 0
}

locals {
  database_url = "postgres://postgres:${ephemeral.random_password.generated["database"].result}@${aws_rds_cluster.trial.endpoint}:5432/postgres?sslmode=verify-full&sslrootcert=/etc/nextgen/rds.pem"

  # What bootstrapUserDocument (packages/config/bootstrap-user.mjs) writes,
  # with a bcrypt hash.
  admin = {
    header = {
      project_id = "proj_platform"
      schema_url = "https://zitadel.com/schemas/v1/default-human-user.json"
      id         = "user_platformadmin"
    }
    attributes = {
      username               = "admin@zitadel.com"
      email                  = "admin@zitadel.com"
      "zitadel.source"       = "cli"
      "zitadel.default_user" = true
    }
    authenticators = {
      password = {
        encoded_hash    = bcrypt(ephemeral.random_password.generated["admin"].result, 12)
        change_required = false
      }
    }
  }
}

# ADMIN_PASSWORD is for people and the smoke test; no container gets it.
resource "aws_secretsmanager_secret_version" "server" {
  secret_id                = aws_secretsmanager_secret.server.id
  secret_string_wo_version = local.secrets_version
  secret_string_wo = jsonencode({
    CLOUD_DATABASE_URL          = local.database_url
    CLOUD_MIGRATOR_DATABASE_URL = local.database_url
    MASTER_KEY_ID               = "${local.name}-${local.secrets_version}"
    MASTER_KEY_PEM_B64 = base64encode(jsonencode({
      kty = "oct"
      alg = "A256KW"
      use = "enc"
      k   = trimsuffix(base64encode(ephemeral.random_password.generated["master_key"].result), "=")
    }))
    BOOTSTRAP_ADMIN_USER_JSON_B64 = base64encode(jsonencode(local.admin))
    ADMIN_PASSWORD                = ephemeral.random_password.generated["admin"].result
  })
}
