# deploy/aws

What runs in our AWS account. So far only the sign-in for Claude reviews of
pull requests on Amazon Bedrock
([how to ask for one](../../CONTRIBUTING.md#asking-claude-for-a-review)):
`claude-review.yaml` makes a role that
`.github/workflows/claude-bedrock-review.yml` signs in to from `main`, and that
can only run one Claude model.

## Set it up

As an administrator of the AWS account, never the organization's management
account:

1. If the organization limits Regions with a service control policy, let that
   policy pass global inference. AWS sends those requests with the Region
   `unspecified`
   ([AWS's example](https://docs.aws.amazon.com/bedrock/latest/userguide/global-cross-region-inference.html)).
2. Allow AWS to keep prompts and answers for up to 30 days and review them.
   Claude Opus 5.6 refuses every request without it
   ([what it means](https://docs.aws.amazon.com/bedrock/latest/userguide/data-retention.html)).

   ```sh
   aws bedrock put-account-data-retention --mode aws_review --region us-east-1
   ```

3. Send Claude Opus 5.6 one message in the Bedrock playground in `us-east-1`.
   The first one subscribes the account to the model, which the role may not
   do.
4. Create the role:

   ```sh
   aws cloudformation deploy --region us-east-1 --stack-name claude-review \
     --template-file deploy/aws/claude-review.yaml --capabilities CAPABILITY_IAM
   ```

5. Save the stack's `Role` output as the repository variable
   `CLAUDE_REVIEW_ROLE_ARN`. Reviews work from then on.

To use another model, change `--model` in the workflow and `Model` in the
template together, then repeat steps 3 and 4.

## Turn it off

Delete the variable `CLAUDE_REVIEW_ROLE_ARN`: the workflow then skips every
comment. To remove the AWS side too, delete the stack `claude-review`.
