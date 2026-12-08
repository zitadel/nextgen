#!/usr/bin/env bash
# One-time setup of the management account for the aws/org root, run by an
# admin of that account in AWS CloudShell (eu-central-1):
#
#   bash infra/aws/org/bootstrap.sh
#
# It makes the state bucket nextgen-org-tofu-state, the GitHub OIDC provider
# (if missing) and two roles for CI:
#
#   nextgen-org-tofu-plan   read-only, for pull requests and main
#   nextgen-org-tofu-apply  only from the infra-org GitHub environment; may
#                           change nothing but the trail, its bucket, log
#                           group, Firehose stream, secret and nextgen-org-*
#                           roles that carry the boundary below
#
# and the managed policy nextgen-org-boundary: every role the apply role
# creates or changes must carry it as permissions boundary, so CI cannot
# make a role (or itself) more powerful than this boundary allows.
#
# This is a script and not an OpenTofu root on purpose: the management account
# should not get the AdministratorAccess apply role the member accounts have.
# Safe to run again; it converges.
set -euo pipefail

REPO=${GITHUB_REPOSITORY:-zitadel/nextgen}
R=eu-central-1
NAME=nextgen-org
ACCT=$(aws sts get-caller-identity --query Account --output text)
MGMT=$(aws organizations describe-organization --query Organization.MasterAccountId --output text)
if [ "$ACCT" != "$MGMT" ]; then
  echo "run this in the organization's management account" >&2
  exit 1
fi

TAGS="Key=project,Value=nextgen Key=environment,Value=org Key=managed-by,Value=opentofu"

# --- state bucket ---------------------------------------------------------------
B=$NAME-tofu-state
if ! aws s3api head-bucket --bucket "$B" 2>/dev/null; then
  aws s3api create-bucket --bucket "$B" --region $R --create-bucket-configuration LocationConstraint=$R >/dev/null
fi
aws s3api put-bucket-versioning --bucket "$B" --versioning-configuration Status=Enabled
aws s3api put-bucket-encryption --bucket "$B" --server-side-encryption-configuration \
  '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"aws:kms"}}]}'
aws s3api put-public-access-block --bucket "$B" --public-access-block-configuration \
  BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
echo "state bucket $B ok"

# --- GitHub OIDC ------------------------------------------------------------------
OIDC=arn:aws:iam::$ACCT:oidc-provider/token.actions.githubusercontent.com
if ! aws iam get-open-id-connect-provider --open-id-connect-provider-arn "$OIDC" >/dev/null 2>&1; then
  aws iam create-open-id-connect-provider --url https://token.actions.githubusercontent.com \
    --client-id-list sts.amazonaws.com --tags $TAGS >/dev/null
fi
echo "oidc provider ok"

trust() {
  jq -n --arg oidc "$OIDC" --argjson subs "$1" '{
    Version: "2012-10-17",
    Statement: [{
      Effect: "Allow",
      Action: "sts:AssumeRoleWithWebIdentity",
      Principal: { Federated: $oidc },
      Condition: { StringEquals: {
        "token.actions.githubusercontent.com:aud": "sts.amazonaws.com",
        "token.actions.githubusercontent.com:sub": $subs
      } }
    }]
  }'
}

role() { # name trust-policy
  if aws iam get-role --role-name "$1" >/dev/null 2>&1; then
    aws iam update-assume-role-policy --role-name "$1" --policy-document "$2"
  else
    aws iam create-role --role-name "$1" --assume-role-policy-document "$2" \
      --max-session-duration 3600 --tags $TAGS >/dev/null
  fi
  aws iam attach-role-policy --role-name "$1" --policy-arn arn:aws:iam::aws:policy/ReadOnlyAccess
}

# --- plan role: read everything, write only the lock file ----------------------------
role $NAME-tofu-plan "$(trust "[\"repo:$REPO:pull_request\",\"repo:$REPO:ref:refs/heads/main\"]")"
aws iam put-role-policy --role-name $NAME-tofu-plan --policy-name tofu-state --policy-document "$(
  jq -n --arg b "arn:aws:s3:::$B" '{
    Version: "2012-10-17",
    Statement: [
      { Effect: "Allow", Action: ["s3:ListBucket"], Resource: $b },
      { Effect: "Allow", Action: ["s3:GetObject"], Resource: ($b + "/*") },
      { Effect: "Allow", Action: ["s3:PutObject", "s3:DeleteObject"], Resource: ($b + "/*.tflock") }
    ]
  }'
)"

# --- permissions boundary for the roles aws/org makes -------------------------------
BOUNDARY=arn:aws:iam::$ACCT:policy/$NAME-boundary
BOUNDARY_DOC=$(jq -n --arg a "$ACCT" --arg n "$NAME" '{
  Version: "2012-10-17",
  Statement: [
    { Sid: "FailedLogsBucket", Effect: "Allow",
      Action: ["s3:AbortMultipartUpload", "s3:GetBucketLocation", "s3:GetObject", "s3:ListBucket",
               "s3:ListBucketMultipartUploads", "s3:PutObject"],
      Resource: ["arn:aws:s3:::\($n)-logs-failed-*", "arn:aws:s3:::\($n)-logs-failed-*/*"] },
    { Sid: "Firehose", Effect: "Allow", Action: ["firehose:PutRecord", "firehose:PutRecordBatch"],
      Resource: "arn:aws:firehose:*:\($a):deliverystream/\($n)-*" },
    { Sid: "TrailLogGroup", Effect: "Allow", Action: ["logs:CreateLogStream", "logs:PutLogEvents"],
      Resource: "arn:aws:logs:*:\($a):log-group:/aws/cloudtrail/\($n):*" },
    { Sid: "DatadogKey", Effect: "Allow", Action: "secretsmanager:GetSecretValue",
      Resource: "arn:aws:secretsmanager:*:\($a):secret:\($n)-*" }
  ]
}')
if aws iam get-policy --policy-arn "$BOUNDARY" >/dev/null 2>&1; then
  # Keep at most 5 versions: drop the oldest non-default one first.
  old=$(aws iam list-policy-versions --policy-arn "$BOUNDARY" \
    --query 'Versions[?!IsDefaultVersion].VersionId' --output text | awk '{print $NF}')
  if [ "$(aws iam list-policy-versions --policy-arn "$BOUNDARY" --query 'length(Versions)')" -ge 5 ]; then
    aws iam delete-policy-version --policy-arn "$BOUNDARY" --version-id "$old"
  fi
  aws iam create-policy-version --policy-arn "$BOUNDARY" --policy-document "$BOUNDARY_DOC" --set-as-default >/dev/null
else
  aws iam create-policy --policy-name $NAME-boundary --policy-document "$BOUNDARY_DOC" --tags $TAGS >/dev/null
fi
echo "boundary $NAME-boundary ok"

# --- apply role: only what infra/aws/org manages ----------------------------------------
role $NAME-tofu-apply "$(trust "[\"repo:$REPO:environment:infra-org\"]")"
aws iam put-role-policy --role-name $NAME-tofu-apply --policy-name org-root --policy-document "$(
  jq -n --arg a "$ACCT" --arg n "$NAME" --arg boundary "$BOUNDARY" '{
    Version: "2012-10-17",
    Statement: [
      { Sid: "StateAndTrailBuckets", Effect: "Allow", Action: "s3:*",
        Resource: ["arn:aws:s3:::\($n)-*", "arn:aws:s3:::\($n)-*/*"] },
      { Sid: "Trail", Effect: "Allow", Action: "cloudtrail:*",
        Resource: "arn:aws:cloudtrail:*:\($a):trail/\($n)-*" },
      { Sid: "TrailList", Effect: "Allow",
        Action: ["cloudtrail:DescribeTrails", "cloudtrail:ListTrails", "cloudtrail:GetTrailStatus", "cloudtrail:ListTags"],
        Resource: "*" },
      { Sid: "OrgTrailAccess", Effect: "Allow",
        Action: ["organizations:EnableAWSServiceAccess"], Resource: "*",
        Condition: { StringEquals: { "organizations:ServicePrincipal": "cloudtrail.amazonaws.com" } } },
      { Sid: "CloudTrailServiceLinkedRole", Effect: "Allow",
        Action: "iam:CreateServiceLinkedRole", Resource: "*",
        Condition: { StringEquals: { "iam:AWSServiceName": "cloudtrail.amazonaws.com" } } },
      { Sid: "LogGroup", Effect: "Allow", Action: "logs:*",
        Resource: ["arn:aws:logs:*:\($a):log-group:/aws/cloudtrail/\($n)", "arn:aws:logs:*:\($a):log-group:/aws/cloudtrail/\($n):*"] },
      { Sid: "Firehose", Effect: "Allow", Action: "firehose:*",
        Resource: "arn:aws:firehose:*:\($a):deliverystream/\($n)-*" },
      { Sid: "DatadogKeySecret", Effect: "Allow", Action: "secretsmanager:*",
        Resource: "arn:aws:secretsmanager:*:\($a):secret:\($n)-*" },
      { Sid: "RolesOnlyWithBoundary", Effect: "Allow",
        Action: ["iam:CreateRole", "iam:PutRolePolicy", "iam:DeleteRolePolicy"],
        Resource: "arn:aws:iam::\($a):role/\($n)-*",
        Condition: { StringEquals: { "iam:PermissionsBoundary": $boundary } } },
      { Sid: "Roles", Effect: "Allow",
        Action: ["iam:DeleteRole", "iam:TagRole", "iam:UntagRole", "iam:UpdateRole",
                 "iam:UpdateAssumeRolePolicy", "iam:PassRole"],
        Resource: "arn:aws:iam::\($a):role/\($n)-*" },
      { Sid: "NeverTheCIRoles", Effect: "Deny", Action: "iam:*",
        Resource: "arn:aws:iam::\($a):role/\($n)-tofu-*" },
      { Sid: "NeverTheBoundary", Effect: "Deny",
        Action: ["iam:CreatePolicyVersion", "iam:DeletePolicy", "iam:DeletePolicyVersion", "iam:SetDefaultPolicyVersion",
                 "iam:PutRolePermissionsBoundary", "iam:DeleteRolePermissionsBoundary", "iam:AttachRolePolicy"],
        Resource: "*" }
    ]
  }'
)"

# --- team access in IAM Identity Center (access.tf) -------------------------------------
# The groups are made here, not by CI, so the apply role can be limited to
# exactly these three: it changes their memberships and nothing else in the
# identity store. A new group needs a line here and in access.tf.
SSO_R=us-east-1
ISID=$(aws sso-admin list-instances --region $SSO_R --query 'Instances[0].IdentityStoreId' --output text)
if [ -z "$ISID" ] || [ "$ISID" = "None" ]; then
  echo "no IAM Identity Center organization instance in $SSO_R" >&2
  exit 1
fi
GROUP_ARNS=()
for g in "admins:Admins of the nextgen AWS accounts." \
         "engineers:Engineers: change Cloud-Preview, read Cloud-Production." \
         "readonly:Read the nextgen AWS accounts."; do
  gn=nextgen-${g%%:*}
  gid=$(aws identitystore get-group-id --region $SSO_R --identity-store-id "$ISID" \
    --alternate-identifier "{\"UniqueAttribute\":{\"AttributePath\":\"displayName\",\"AttributeValue\":\"$gn\"}}" \
    --query GroupId --output text 2>/dev/null || true)
  if [ -z "$gid" ] || [ "$gid" = "None" ]; then
    gid=$(aws identitystore create-group --region $SSO_R --identity-store-id "$ISID" \
      --display-name "$gn" --description "${g#*:}" --query GroupId --output text)
  fi
  GROUP_ARNS+=("arn:aws:identitystore:::group/$gid")
done
echo "groups ok"

# Apply role: memberships of the three groups above, and permission sets tagged
# managed-by=opentofu, assigned to member accounts only. Never another group,
# never a hand-made permission set (it cannot tag one to take it over), never
# the management account (its access stays by hand), never users (Google
# Workspace provisions them), never the instance or its applications.
aws iam put-role-policy --role-name $NAME-tofu-apply --policy-name identity-center --policy-document "$(
  jq -n --arg a "$ACCT" --arg isid "$ISID" --args '$ARGS.positional as $groups | {
    Version: "2012-10-17",
    Statement: [
      { Sid: "Instance", Effect: "Allow",
        Action: ["sso:CreatePermissionSet", "sso:UpdatePermissionSet", "sso:DeletePermissionSet",
                 "sso:AttachManagedPolicyToPermissionSet", "sso:DetachManagedPolicyFromPermissionSet",
                 "sso:PutInlinePolicyToPermissionSet", "sso:DeleteInlinePolicyFromPermissionSet",
                 "sso:ProvisionPermissionSet", "sso:CreateAccountAssignment", "sso:DeleteAccountAssignment",
                 "sso:TagResource", "sso:UntagResource"],
        Resource: "arn:aws:sso:::instance/*" },
      { Sid: "NewPermissionSetsTagged", Effect: "Allow",
        Action: "sso:CreatePermissionSet",
        Resource: "arn:aws:sso:::permissionSet/*",
        Condition: { StringEquals: { "aws:RequestTag/managed-by": "opentofu" } } },
      { Sid: "OwnPermissionSets", Effect: "Allow",
        Action: ["sso:UpdatePermissionSet", "sso:DeletePermissionSet",
                 "sso:AttachManagedPolicyToPermissionSet", "sso:DetachManagedPolicyFromPermissionSet",
                 "sso:PutInlinePolicyToPermissionSet", "sso:DeleteInlinePolicyFromPermissionSet",
                 "sso:ProvisionPermissionSet", "sso:CreateAccountAssignment", "sso:DeleteAccountAssignment",
                 "sso:TagResource", "sso:UntagResource"],
        Resource: "arn:aws:sso:::permissionSet/*",
        Condition: { StringEquals: { "aws:ResourceTag/managed-by": "opentofu" } } },
      { Sid: "NeverHandMadePermissionSets", Effect: "Deny",
        Action: ["sso:UpdatePermissionSet", "sso:DeletePermissionSet",
                 "sso:AttachManagedPolicyToPermissionSet", "sso:DetachManagedPolicyFromPermissionSet",
                 "sso:PutInlinePolicyToPermissionSet", "sso:DeleteInlinePolicyFromPermissionSet",
                 "sso:ProvisionPermissionSet", "sso:CreateAccountAssignment", "sso:DeleteAccountAssignment",
                 "sso:TagResource", "sso:UntagResource"],
        Resource: "arn:aws:sso:::permissionSet/*",
        Condition: { StringNotEquals: { "aws:ResourceTag/managed-by": "opentofu" } } },
      { Sid: "MemberAccounts", Effect: "Allow",
        Action: ["sso:ProvisionPermissionSet", "sso:CreateAccountAssignment", "sso:DeleteAccountAssignment"],
        Resource: "arn:aws:sso:::account/*" },
      { Sid: "NeverTheManagementAccount", Effect: "Deny",
        Action: ["sso:ProvisionPermissionSet", "sso:CreateAccountAssignment", "sso:DeleteAccountAssignment"],
        Resource: "arn:aws:sso:::account/\($a)" },
      { Sid: "MembershipsOfOurGroups", Effect: "Allow",
        Action: ["identitystore:CreateGroupMembership", "identitystore:DeleteGroupMembership"],
        Resource: ([ "arn:aws:identitystore::\($a):identitystore/\($isid)",
                     "arn:aws:identitystore:::user/*",
                     "arn:aws:identitystore:::membership/*" ] + $groups) },
      { Sid: "NeverUsersOrTheInstance", Effect: "Deny",
        Action: ["identitystore:CreateUser", "identitystore:UpdateUser", "identitystore:DeleteUser",
                 "identitystore:CreateGroup", "identitystore:UpdateGroup", "identitystore:DeleteGroup",
                 "sso:CreateInstance", "sso:UpdateInstance", "sso:DeleteInstance",
                 "sso:CreateInstanceAccessControlAttributeConfiguration",
                 "sso:UpdateInstanceAccessControlAttributeConfiguration",
                 "sso:DeleteInstanceAccessControlAttributeConfiguration",
                 "sso:CreateApplication", "sso:UpdateApplication", "sso:DeleteApplication",
                 "sso:PutApplicationAssignmentConfiguration", "sso:CreateApplicationAssignment",
                 "sso:CreateTrustedTokenIssuer", "sso:UpdateTrustedTokenIssuer", "sso:DeleteTrustedTokenIssuer"],
        Resource: "*" }
    ]
  }' "${GROUP_ARNS[@]}"
)"
echo "apply role $NAME-tofu-apply ok"

echo
echo "Put these into GitHub (Settings > Secrets and variables > Actions):"
echo "  repository secret AWS_ORG_PLAN_ROLE_ARN = $(aws iam get-role --role-name $NAME-tofu-plan --query Role.Arn --output text)"
echo "  repository secret AWS_ORG_ACCOUNT_ID    = $ACCT"
echo "  environment infra-org, secret AWS_APPLY_ROLE_ARN = $(aws iam get-role --role-name $NAME-tofu-apply --query Role.Arn --output text)"
echo "  environment infra-org, secret AWS_ACCOUNT_ID     = $ACCT"
echo "  environment infra-org, secret DD_API_KEY         = the same Datadog API key as infra-preview"
echo "  repository secret AWS_ORG_ACCESS_MEMBERS = {\"admins\":[\"you@example.com\"],\"engineers\":[],\"readonly\":[]} (Identity Center user names)"
