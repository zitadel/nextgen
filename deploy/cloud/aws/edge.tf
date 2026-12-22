# CloudFront is the only public entry. It reaches the load balancer inside
# the network (a VPC origin). Without a domain of our own the load balancer
# has no certificate, so that stretch is HTTP and X-Forwarded-Proto says
# http: the router's ROUTER_FORWARDED_PROTO corrects it.
resource "aws_lb" "trial" {
  name                       = local.name
  internal                   = true
  load_balancer_type         = "application"
  security_groups            = [aws_security_group.alb.id]
  subnets                    = aws_subnet.private[*].id
  drop_invalid_header_fields = true
}

resource "aws_lb_target_group" "router" {
  name                 = local.name
  vpc_id               = aws_vpc.trial.id
  target_type          = "ip"
  protocol             = "HTTP"
  port                 = 8080
  deregistration_delay = 15

  health_check {
    path     = "/readyz"
    interval = 10
    timeout  = 5
  }
}

resource "aws_lb_listener" "http" {
  load_balancer_arn = aws_lb.trial.arn
  protocol          = "HTTP"
  port              = 80

  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.router.arn
  }
}

resource "aws_cloudfront_vpc_origin" "alb" {
  vpc_origin_endpoint_config {
    name                   = local.name
    arn                    = aws_lb.trial.arn
    http_port              = 80
    https_port             = 443
    origin_protocol_policy = "http-only"

    origin_ssl_protocols {
      items    = ["TLSv1.2"]
      quantity = 1
    }
  }

  # It connects from an address in the network, which needs the gateway.
  depends_on = [aws_internet_gateway.trial]
}

data "aws_cloudfront_cache_policy" "managed" {
  for_each = toset(["CachingDisabled", "CachingOptimized"])
  name     = "Managed-${each.key}"
}

# Everything the browser sent, Host included: the server compares Host with
# the page a request came from.
data "aws_cloudfront_origin_request_policy" "all_viewer" {
  name = "Managed-AllViewer"
}

# Pages, for as long as they say. The docs answer Markdown or HTML by
# Accept, and Next.js answers a page or its data by the others. No cookie is
# in the key, so none reaches the app and signed-in visitors share a copy.
resource "aws_cloudfront_cache_policy" "pages" {
  name        = "${local.name}-pages"
  min_ttl     = 0
  default_ttl = 0
  max_ttl     = 31536000

  parameters_in_cache_key_and_forwarded_to_origin {
    enable_accept_encoding_gzip   = true
    enable_accept_encoding_brotli = true

    cookies_config {
      cookie_behavior = "none"
    }
    query_strings_config {
      query_string_behavior = "all"
    }
    headers_config {
      header_behavior = "whitelist"
      headers {
        items = [
          "Accept",
          "Host",
          "Next-Router-Prefetch",
          "Next-Router-Segment-Prefetch",
          "Next-Router-State-Tree",
          "Next-Url",
          "RSC",
        ]
      }
    }
  }
}

locals {
  assets = ["/_next/static/*", "/docs/_next/static/*", "/console/assets/*"]
  pages  = ["/", "/changelog*", "/docs*"]
  # The first match wins, so what lives under /docs comes before /docs*. The
  # docs' API takes POST (feedback, the MCP server) and is not cached.
  behaviors = concat(
    [for path in local.assets : { path = path, cache = data.aws_cloudfront_cache_policy.managed["CachingOptimized"].id, request = null }],
    [{ path = "/docs/api/*", cache = data.aws_cloudfront_cache_policy.managed["CachingDisabled"].id, request = data.aws_cloudfront_origin_request_policy.all_viewer.id }],
    [for path in local.pages : { path = path, cache = aws_cloudfront_cache_policy.pages.id, request = null }],
  )
}

resource "aws_cloudfront_distribution" "trial" {
  enabled         = true
  comment         = local.name
  http_version    = "http2and3"
  is_ipv6_enabled = true
  price_class     = "PriceClass_100"

  origin {
    origin_id   = "bundle"
    domain_name = aws_lb.trial.dns_name

    vpc_origin_config {
      vpc_origin_id       = aws_cloudfront_vpc_origin.alb.id
      origin_read_timeout = 60
    }
  }

  default_cache_behavior {
    target_origin_id         = "bundle"
    viewer_protocol_policy   = "redirect-to-https"
    allowed_methods          = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"]
    cached_methods           = ["GET", "HEAD"]
    cache_policy_id          = data.aws_cloudfront_cache_policy.managed["CachingDisabled"].id
    origin_request_policy_id = data.aws_cloudfront_origin_request_policy.all_viewer.id
  }

  dynamic "ordered_cache_behavior" {
    for_each = local.behaviors
    content {
      path_pattern             = ordered_cache_behavior.value.path
      target_origin_id         = "bundle"
      viewer_protocol_policy   = "redirect-to-https"
      allowed_methods          = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"]
      cached_methods           = ["GET", "HEAD"]
      compress                 = true
      cache_policy_id          = ordered_cache_behavior.value.cache
      origin_request_policy_id = ordered_cache_behavior.value.request
    }
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  viewer_certificate {
    cloudfront_default_certificate = true
  }
}

output "url" {
  value = local.url
}

output "distribution" {
  value = aws_cloudfront_distribution.trial.id
}
