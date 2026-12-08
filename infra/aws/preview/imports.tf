# Aurora created these log groups itself when the clusters came up (before
# OpenTofu managed them). Adopt them; no-ops once they are in state.

import {
  to = module.env.module.cp_euc1.aws_cloudwatch_log_group.postgresql
  id = "/aws/rds/cluster/nextgen-preview-cp-euc1/postgresql"
}

import {
  to = module.env.module.cp_use1.aws_cloudwatch_log_group.postgresql
  id = "/aws/rds/cluster/nextgen-preview-cp-use1/postgresql"
}

import {
  to = module.env.module.cell_eu1.aws_cloudwatch_log_group.postgresql
  id = "/aws/rds/cluster/nextgen-preview-eu1/postgresql"
}

import {
  to = module.env.module.cell_us1.aws_cloudwatch_log_group.postgresql
  id = "/aws/rds/cluster/nextgen-preview-us1/postgresql"
}
