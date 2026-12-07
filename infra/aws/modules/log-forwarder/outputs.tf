output "stream_arn" {
  value = aws_kinesis_firehose_delivery_stream.this.arn
}

output "failed_bucket" {
  description = "Where logs Datadog refused after 5 minutes of retries end up (kept 14 days)."
  value       = aws_s3_bucket.failed.bucket
}

output "datadog_secret_arn" {
  description = "The apply job writes {\"api_key\": ...} here; the value is never in state."
  value       = aws_secretsmanager_secret.datadog.arn
}
