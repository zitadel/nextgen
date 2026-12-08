# Both accounts were bootstrapped by hand with the AWS CLI on 2026-12-07
# (same names and settings as below). These blocks adopt those resources on
# the first `tofu apply`; they are no-ops once the resources are in state.

import {
  to = aws_s3_bucket.state
  id = "${local.name}-tofu-state"
}

import {
  to = aws_s3_bucket_versioning.state
  id = "${local.name}-tofu-state"
}

import {
  to = aws_s3_bucket_server_side_encryption_configuration.state
  id = "${local.name}-tofu-state"
}

import {
  to = aws_s3_bucket_public_access_block.state
  id = "${local.name}-tofu-state"
}

import {
  to = aws_iam_openid_connect_provider.github
  id = "arn:aws:iam::${var.account_id}:oidc-provider/token.actions.githubusercontent.com"
}

import {
  to = aws_iam_role.plan
  id = "${local.name}-tofu-plan"
}

import {
  to = aws_iam_role_policy_attachment.plan_read
  id = "${local.name}-tofu-plan/arn:aws:iam::aws:policy/ReadOnlyAccess"
}

import {
  to = aws_iam_role_policy.plan_state
  id = "${local.name}-tofu-plan:tofu-state"
}

import {
  to = aws_iam_role.apply
  id = "${local.name}-tofu-apply"
}

import {
  to = aws_iam_role_policy_attachment.apply_admin
  id = "${local.name}-tofu-apply/arn:aws:iam::aws:policy/AdministratorAccess"
}
