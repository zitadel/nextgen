# deploy/aws

`claude-review.yaml` makes the role that
`.github/workflows/claude-bedrock-review.yml` signs in to
([how to ask for a review](../../CONTRIBUTING.md#asking-claude-for-a-review)).
Only `main` of this repository can use it, and it can only run one Claude model.
No key is stored.

## Set it up

As an administrator of the AWS account:

1. Get the account ready for the model
   ([Claude Code on Amazon Bedrock](https://code.claude.com/docs/en/amazon-bedrock)):

   - Its quota of tokens per minute (`L-EDA44CF4`) can be 0 in a new account.
     Ask for 2,000,000.
   - It refuses every request until AWS may keep prompts and answers for up to
     30 days and review them
     ([what it means](https://docs.aws.amazon.com/bedrock/latest/userguide/data-retention.html)):
     `aws bedrock put-account-data-retention --mode aws_review --region us-east-1`
   - Send it one message in the Bedrock playground. The first one subscribes the
     account to it, which the role may not do.

2. Create the role. If the account already trusts GitHub
   (`aws iam list-open-id-connect-providers`), add
   `--parameter-overrides GitHubProvider=<its ARN>`.

   ```sh
   aws cloudformation deploy --region us-east-1 --stack-name claude-review \
     --template-file deploy/aws/claude-review.yaml --capabilities CAPABILITY_IAM
   ```

3. Save the stack's `Role` output as the repository variable
   `CLAUDE_REVIEW_ROLE_ARN`.

To use another model, change it in the workflow and in the template.

## Turn it off

Delete the variable `CLAUDE_REVIEW_ROLE_ARN`. To remove the AWS side too, delete
the stack `claude-review`.
