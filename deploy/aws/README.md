# deploy/aws

What runs in our AWS account. So far only the sign-in for Claude reviews of
pull requests on Amazon Bedrock
([how to ask for one](../../CONTRIBUTING.md#asking-claude-for-a-review)):
`claude-review.yaml` makes a role that
`.github/workflows/claude-bedrock-review.yml` signs in to from `main`, and that
can only run one Claude model.

## Set it up

As an administrator of the AWS account. A member account is better than the
organization's management account, which no service control policy limits. The
trial can use either, because the role can do nothing else.

1. Check the quota, in tokens per minute. A new account can have 0, and each
   request reserves its input plus 128,000.

   ```sh
   aws service-quotas get-service-quota --region us-east-1 \
     --service-code bedrock --quota-code L-EDA44CF4 --query Quota.Value
   ```

   Below 2,000,000, ask for more. AWS may first want to check your identity:
   the link is in the support case that this opens.

   ```sh
   aws service-quotas request-service-quota-increase --region us-east-1 \
     --service-code bedrock --quota-code L-EDA44CF4 --desired-value 2000000
   ```

2. If a service control policy limits the account's Regions, let it pass global
   inference. AWS sends those requests with the Region `unspecified`
   ([AWS's example](https://docs.aws.amazon.com/bedrock/latest/userguide/global-cross-region-inference.html)).
3. Allow AWS to keep prompts and answers for up to 30 days and review them. The
   model refuses every request without it
   ([what it means](https://docs.aws.amazon.com/bedrock/latest/userguide/data-retention.html)).

   ```sh
   aws bedrock put-account-data-retention --mode aws_review --region us-east-1
   ```

4. Send the model one message. The first one subscribes the account to it, which
   the role may not do, and an error names what is still missing.

   ```sh
   aws bedrock-runtime converse --region us-east-1 \
     --model-id global.anthropic.claude-opus-5-6 \
     --messages '[{"role":"user","content":[{"text":"Hello"}]}]'
   ```

5. Create the role. An account can trust GitHub's sign-in only once: if
   `aws iam list-open-id-connect-providers` already lists
   `token.actions.githubusercontent.com`, add
   `--parameter-overrides GitHubProvider=<its ARN>`.

   ```sh
   aws cloudformation deploy --region us-east-1 --stack-name claude-review \
     --template-file deploy/aws/claude-review.yaml --capabilities CAPABILITY_IAM
   ```

6. Save the stack's `Role` output as the repository variable
   `CLAUDE_REVIEW_ROLE_ARN`. Reviews work from then on.

To use another model, change `--model` in the workflow and `Model` in the
template together, then repeat steps 1, 4 and 5 for it. Each model has its own
quota code.

## Turn it off

Delete the variable `CLAUDE_REVIEW_ROLE_ARN`: the workflow then skips every
comment. To remove the AWS side too, delete the stack `claude-review`.
