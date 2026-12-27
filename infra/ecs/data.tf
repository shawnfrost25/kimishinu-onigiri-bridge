data "aws_iam_role" "kimishinu-exec-role" {
  name = "kimishinu-exec-${var.env}-role"
}

data "aws_iam_role" "kimishinu-task-role" {
  name = "kimishinu-task-${var.env}-role"
}

data "aws_caller_identity" "kimishinu-identity" {}
data "aws_region" "kimishinu-region" {}
