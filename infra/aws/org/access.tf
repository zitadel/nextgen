# Team access to the AWS accounts through IAM Identity Center (the
# organization instance; its home region is us-east-1). People sign in with
# Google Workspace; Google provisions users only, not groups.
# bootstrap.sh makes the three groups and limits the apply role to their
# memberships; this file looks them up by name.
#
#   group               Cloud-Preview       Cloud-Production
#   nextgen-admins      nextgen-admin       nextgen-admin
#   nextgen-engineers   nextgen-developer   nextgen-readonly
#   nextgen-readonly    nextgen-readonly    nextgen-readonly
#
# Who is in which group comes from var.access_members (a GitHub secret), so
# no one's email is in this public repository. Resource addresses use a hash
# of the email for the same reason: plan summaries print addresses.
#
# The management account is not assigned here: the apply role may not touch
# its assignments (bootstrap.sh), so management access stays by hand. Every
# permission set here carries managed-by=opentofu, and the apply role may only
# change or assign permission sets with that tag; hand-made ones are out of
# its reach.

provider "aws" {
  alias               = "sso"
  region              = "us-east-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = { project = "nextgen", environment = "org", managed-by = "opentofu" }
  }
}

variable "access_members" {
  description = "Emails (the Identity Center user names) per group: admins, engineers, readonly."
  type        = map(list(string))
  default     = {}
  sensitive   = true
  validation {
    condition     = alltrue([for g in keys(var.access_members) : contains(["admins", "engineers", "readonly"], g)])
    error_message = "access_members keys must be admins, engineers or readonly."
  }
}

data "aws_ssoadmin_instances" "this" {
  provider = aws.sso
}

locals {
  sso_instance   = one(data.aws_ssoadmin_instances.this.arns)
  identity_store = one(data.aws_ssoadmin_instances.this.identity_store_ids)

  # Member accounts by name, so their ids stay out of the repository.
  account_ids = {
    for a in data.aws_organizations_organization.this.accounts :
    a.name => a.id if a.status == "ACTIVE"
  }

  accounts = {
    preview = local.account_ids["Cloud-Preview"]
    prod    = local.account_ids["Cloud-Production"]
  }

  permission_sets = {
    Admin = {
      description = "Full access. Two-hour sessions."
      session     = "PT2H"
      policy      = "arn:aws:iam::aws:policy/AdministratorAccess"
    }
    Developer = {
      description = "Everything but IAM and the organization (PowerUserAccess)."
      session     = "PT8H"
      policy      = "arn:aws:iam::aws:policy/PowerUserAccess"
    }
    ReadOnly = {
      description = "Read-only, without the OpenTofu state (it holds database passwords)."
      session     = "PT8H"
      policy      = "arn:aws:iam::aws:policy/ReadOnlyAccess"
    }
  }

  # Made by bootstrap.sh (with their descriptions); add a group there first.
  groups = toset(["admins", "engineers", "readonly"])

  assignments = {
    "admins/preview"    = { group = "admins", account = "preview", set = "Admin" }
    "admins/prod"       = { group = "admins", account = "prod", set = "Admin" }
    "engineers/preview" = { group = "engineers", account = "preview", set = "Developer" }
    "engineers/prod"    = { group = "engineers", account = "prod", set = "ReadOnly" }
    "readonly/preview"  = { group = "readonly", account = "preview", set = "ReadOnly" }
    "readonly/prod"     = { group = "readonly", account = "prod", set = "ReadOnly" }
  }

  # "<group>/<12 hex of sha256(email)>" => email
  memberships = merge([
    for g, emails in nonsensitive(var.access_members) : {
      for e in emails : "${g}/${substr(sha256(lower(e)), 0, 12)}" => lower(e)
    }
  ]...)

  members = { for e in distinct(values(local.memberships)) : substr(sha256(e), 0, 12) => e }
}

resource "aws_ssoadmin_permission_set" "this" {
  provider         = aws.sso
  for_each         = local.permission_sets
  instance_arn     = local.sso_instance
  name             = "nextgen-${lower(each.key)}"
  description      = each.value.description
  session_duration = each.value.session
}

resource "aws_ssoadmin_managed_policy_attachment" "this" {
  provider           = aws.sso
  for_each           = local.permission_sets
  instance_arn       = local.sso_instance
  permission_set_arn = aws_ssoadmin_permission_set.this[each.key].arn
  managed_policy_arn = each.value.policy
}

# ReadOnlyAccess can read every bucket, and the state buckets hold the
# database master passwords.
resource "aws_ssoadmin_permission_set_inline_policy" "readonly" {
  provider           = aws.sso
  instance_arn       = local.sso_instance
  permission_set_arn = aws_ssoadmin_permission_set.this["ReadOnly"].arn
  inline_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid      = "NoTofuState"
      Effect   = "Deny"
      Action   = "s3:GetObject*"
      Resource = "arn:aws:s3:::nextgen-*-tofu-state/*"
    }]
  })
}

data "aws_identitystore_group" "this" {
  provider          = aws.sso
  for_each          = local.groups
  identity_store_id = local.identity_store
  alternate_identifier {
    unique_attribute {
      attribute_path  = "DisplayName"
      attribute_value = "nextgen-${each.key}"
    }
  }
}

data "aws_identitystore_user" "member" {
  provider          = aws.sso
  for_each          = local.members
  identity_store_id = local.identity_store
  alternate_identifier {
    unique_attribute {
      attribute_path  = "UserName"
      attribute_value = each.value
    }
  }
}

resource "aws_identitystore_group_membership" "this" {
  provider          = aws.sso
  for_each          = local.memberships
  identity_store_id = local.identity_store
  group_id          = data.aws_identitystore_group.this[split("/", each.key)[0]].group_id
  member_id         = data.aws_identitystore_user.member[split("/", each.key)[1]].user_id
}

resource "aws_ssoadmin_account_assignment" "this" {
  provider           = aws.sso
  for_each           = local.assignments
  instance_arn       = local.sso_instance
  permission_set_arn = aws_ssoadmin_permission_set.this[each.value.set].arn
  principal_type     = "GROUP"
  principal_id       = data.aws_identitystore_group.this[each.value.group].group_id
  target_type        = "AWS_ACCOUNT"
  target_id          = local.accounts[each.value.account]

  # A changed permission set must be provisioned before it is assigned.
  depends_on = [
    aws_ssoadmin_managed_policy_attachment.this,
    aws_ssoadmin_permission_set_inline_policy.readonly,
  ]
}

output "access_portal" {
  description = "Where people sign in."
  value       = "https://${local.identity_store}.awsapps.com/start"
}
