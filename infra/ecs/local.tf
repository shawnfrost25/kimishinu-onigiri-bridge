locals {
  cpu                = var.env == "prod" ? "512" : "256"
  memory             = var.env == "prod" ? "1024" : "512"
  execution_role_arn = data.aws_iam_role.kimishinu-exec-role.arn
  task_role_arn      = data.aws_iam_role.kimishinu-task-role.arn
  registry           = "${data.aws_caller_identity.kimishinu-identity.account_id}.dkr.ecr.${data.aws_region.kimishinu-region.region}.amazonaws.com"
}
