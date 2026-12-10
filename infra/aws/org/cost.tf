# Being removed: the organization's CUR 2.0 export existed for Datadog Cloud
# Cost, which is gone. This apply deletes the export and empties the bucket
# (force_destroy); a follow-up removes the bucket and the us-east-1 provider,
# which OpenTofu still needs to delete the export.

provider "aws" {
  alias               = "us_east_1"
  region              = "us-east-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = { project = "nextgen", environment = "org", managed-by = "opentofu" }
  }
}

resource "aws_s3_bucket" "cur" {
  bucket_prefix = "${local.name}-cur-"
  force_destroy = true
  tags          = local.tags
}

resource "aws_s3_bucket_public_access_block" "cur" {
  bucket                  = aws_s3_bucket.cur.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}
