# Cost and Usage Report 2.0 (an AWS Data Export) of the whole organization,
# for Datadog Cloud Cost. It lives here because only the management account
# sees every member account's bill. Datadog reads it with the role that
# datadog/org makes; that root also registers the export with Datadog.
#
# Data Exports is a us-east-1 API; the bucket stays in eu-central-1 with the
# rest of this account. Settings follow Datadog's setup guide: hourly, with
# resource ids and split cost allocation data, a new version per refresh.

provider "aws" {
  alias               = "us_east_1"
  region              = "us-east-1"
  allowed_account_ids = [var.account_id]
  default_tags {
    tags = { project = "nextgen", environment = "org", managed-by = "opentofu" }
  }
}

locals {
  cur_name   = "${local.name}-cur"
  cur_prefix = "cur"
}

resource "aws_s3_bucket" "cur" {
  bucket_prefix = "${local.cur_name}-"
  tags          = local.tags
}

resource "aws_s3_bucket_public_access_block" "cur" {
  bucket                  = aws_s3_bucket.cur.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# Every refresh writes a new version of the month's files. Datadog takes up
# to 15 months of history, so older files only cost storage.
resource "aws_s3_bucket_lifecycle_configuration" "cur" {
  bucket = aws_s3_bucket.cur.id
  rule {
    id     = "expire"
    status = "Enabled"
    filter {}
    expiration {
      days = 500
    }
  }
}

# The bucket policy AWS requires for Data Exports: writes only for exports of
# this account, plus the bucket ACL and policy reads Data Exports uses to check
# the bucket before delivering (as in AWS's Cloud Intelligence Dashboards).
resource "aws_s3_bucket_policy" "cur" {
  bucket = aws_s3_bucket.cur.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid       = "DataExportsWrite"
        Effect    = "Allow"
        Principal = { Service = "bcm-data-exports.amazonaws.com" }
        Action    = "s3:PutObject"
        Resource  = "${aws_s3_bucket.cur.arn}/*"
        Condition = {
          ArnLike      = { "aws:SourceArn" = "arn:aws:bcm-data-exports:us-east-1:${var.account_id}:export/*" }
          StringEquals = { "aws:SourceAccount" = var.account_id }
        }
      },
      {
        Sid       = "DataExportsCheckBucket"
        Effect    = "Allow"
        Principal = { Service = "bcm-data-exports.amazonaws.com" }
        Action    = ["s3:GetBucketAcl", "s3:GetBucketPolicy"]
        Resource  = aws_s3_bucket.cur.arn
        Condition = { StringEquals = { "aws:SourceAccount" = var.account_id } }
      },
    ]
  })
}

resource "aws_bcmdataexports_export" "cur" {
  provider = aws.us_east_1

  export {
    name        = local.cur_name
    description = "CUR 2.0 of the organization, read by Datadog Cloud Cost."

    data_query {
      # Every CUR 2.0 column for these table settings (Data Exports has no
      # SELECT *). Column list as in AWS's Cloud Intelligence Dashboards,
      # plus line_item_user_identifier, which Datadog's validation requires.
      query_statement = join(", ", [
        "SELECT bill_bill_type", "bill_billing_entity", "bill_billing_period_end_date", "bill_billing_period_start_date",
        "bill_invoice_id", "bill_invoicing_entity", "bill_payer_account_id", "bill_payer_account_name",
        "cost_category", "discount", "discount_bundled_discount", "discount_total_discount",
        "identity_line_item_id", "identity_time_interval",
        "line_item_availability_zone", "line_item_blended_cost", "line_item_blended_rate", "line_item_currency_code",
        "line_item_legal_entity", "line_item_line_item_description", "line_item_line_item_type",
        "line_item_net_unblended_cost", "line_item_net_unblended_rate", "line_item_normalization_factor",
        "line_item_normalized_usage_amount", "line_item_operation", "line_item_product_code", "line_item_resource_id",
        "line_item_tax_type", "line_item_unblended_cost", "line_item_unblended_rate", "line_item_usage_account_id",
        "line_item_usage_account_name", "line_item_usage_amount", "line_item_usage_end_date",
        "line_item_usage_start_date", "line_item_usage_type", "line_item_user_identifier",
        "pricing_currency", "pricing_lease_contract_length", "pricing_offering_class", "pricing_public_on_demand_cost",
        "pricing_public_on_demand_rate", "pricing_purchase_option", "pricing_rate_code", "pricing_rate_id",
        "pricing_term", "pricing_unit",
        "product", "product_comment", "product_fee_code", "product_fee_description", "product_from_location",
        "product_from_location_type", "product_from_region_code", "product_instance_family", "product_instance_type",
        "product_instancesku", "product_location", "product_location_type", "product_operation",
        "product_pricing_unit", "product_product_family", "product_region_code", "product_servicecode",
        "product_sku", "product_to_location", "product_to_location_type", "product_to_region_code",
        "product_usagetype",
        "reservation_amortized_upfront_cost_for_usage", "reservation_amortized_upfront_fee_for_billing_period",
        "reservation_availability_zone", "reservation_effective_cost", "reservation_end_time",
        "reservation_modification_status", "reservation_net_amortized_upfront_cost_for_usage",
        "reservation_net_amortized_upfront_fee_for_billing_period", "reservation_net_effective_cost",
        "reservation_net_recurring_fee_for_usage", "reservation_net_unused_amortized_upfront_fee_for_billing_period",
        "reservation_net_unused_recurring_fee", "reservation_net_upfront_value",
        "reservation_normalized_units_per_reservation", "reservation_number_of_reservations",
        "reservation_recurring_fee_for_usage", "reservation_reservation_a_r_n", "reservation_start_time",
        "reservation_subscription_id", "reservation_total_reserved_normalized_units",
        "reservation_total_reserved_units", "reservation_units_per_reservation",
        "reservation_unused_amortized_upfront_fee_for_billing_period", "reservation_unused_normalized_unit_quantity",
        "reservation_unused_quantity", "reservation_unused_recurring_fee", "reservation_upfront_value",
        "resource_tags",
        "savings_plan_amortized_upfront_commitment_for_billing_period", "savings_plan_end_time",
        "savings_plan_instance_type_family", "savings_plan_net_amortized_upfront_commitment_for_billing_period",
        "savings_plan_net_recurring_commitment_for_billing_period", "savings_plan_net_savings_plan_effective_cost",
        "savings_plan_offering_type", "savings_plan_payment_option", "savings_plan_purchase_term",
        "savings_plan_recurring_commitment_for_billing_period", "savings_plan_region",
        "savings_plan_savings_plan_a_r_n", "savings_plan_savings_plan_effective_cost",
        "savings_plan_savings_plan_rate", "savings_plan_start_time", "savings_plan_total_commitment_to_date",
        "savings_plan_used_commitment",
        "split_line_item_actual_usage", "split_line_item_net_split_cost", "split_line_item_net_unused_cost",
        "split_line_item_parent_resource_id", "split_line_item_public_on_demand_split_cost",
        "split_line_item_public_on_demand_unused_cost", "split_line_item_reserved_usage",
        "split_line_item_split_cost", "split_line_item_split_usage", "split_line_item_split_usage_ratio",
        "split_line_item_unused_cost",
        "tags FROM COST_AND_USAGE_REPORT",
      ])

      # The provider wants every setting spelled out once any is set.
      table_configurations = {
        COST_AND_USAGE_REPORT = {
          BILLING_VIEW_ARN                      = "arn:aws:billing::${var.account_id}:billingview/primary"
          TIME_GRANULARITY                      = "HOURLY"
          INCLUDE_RESOURCES                     = "TRUE"
          INCLUDE_SPLIT_COST_ALLOCATION_DATA    = "TRUE"
          INCLUDE_MANUAL_DISCOUNT_COMPATIBILITY = "FALSE"
          INCLUDE_CAPACITY_RESERVATION_DATA     = "FALSE"
          INCLUDE_IAM_PRINCIPAL_DATA            = "FALSE"
          INCLUDE_STANDARDIZED_COST_AND_RATE    = "FALSE"
        }
      }
    }

    destination_configurations {
      s3_destination {
        s3_bucket = aws_s3_bucket.cur.bucket
        s3_prefix = local.cur_prefix
        s3_region = "eu-central-1"
        s3_output_configurations {
          overwrite   = "CREATE_NEW_REPORT"
          format      = "PARQUET"
          compression = "PARQUET"
          output_type = "CUSTOM"
        }
      }
    }

    refresh_cadence {
      frequency = "SYNCHRONOUS"
    }
  }

  # Data Exports checks it may write to the bucket when it creates the export.
  depends_on = [aws_s3_bucket_policy.cur]
}

output "cur" {
  description = "Where the CUR 2.0 export lands; datadog/org points Datadog Cloud Cost at it."
  value = {
    bucket = aws_s3_bucket.cur.bucket
    region = "eu-central-1"
    prefix = local.cur_prefix
    name   = local.cur_name
  }
}
