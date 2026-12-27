locals {
  github_environments = toset(["staging", "prod"])
}

// FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/iam_policy_document.html#basic-example
// FIND DOCUMENTATION: https://medium.com/@khantanseer/terraform-guide-to-iam-policies-the-two-cases-you-need-to-know-07cb8f76afee

data "aws_iam_policy_document" "kimishinu-gha-permissions" {
  // FIND DOCUMENTATION: https://docs.aws.amazon.com/AmazonECR/latest/userguide/security_iam_id-based-policy-examples.html#security_iam_id-based-policy-examples-access-one-bucket
  statement {
    effect    = "Allow"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }

  statement {
    effect = "Allow"

    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:GetDownloadUrlForLayer",
      "ecr:GetRepositoryPolicy",
      "ecr:DescribeRepositories",
      "ecr:ListImages",
      "ecr:DescribeImages",
      "ecr:BatchGetImage",
      "ecr:InitiateLayerUpload",
      "ecr:UploadLayerPart",
      "ecr:CompleteLayerUpload",
      "ecr:PutImage"
    ]

    resources = [aws_ecr_repository.kimishinu-repo.arn]
  }
}

// FIND DOCUMENTATION: https://12footsteps.medium.com/revolutionizing-ci-cd-security-a-complete-guide-to-openid-connect-in-github-actions-fef32605e01c
data "aws_iam_policy_document" "kimishinu-gha-trust" {
  for_each = local.github_environments

  statement {
    effect = "Allow"

    principals {
      type        = "Federated"
      identifiers = ["arn:aws:iam::${data.aws_caller_identity.kimishinu-identity.account_id}:oidc-provider/token.actions.githubusercontent.com"]
    }

    actions = ["sts:AssumeRoleWithWebIdentity"]

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:shawnfrost25@269482865/kimishinu-onigiri-bridge@1444390288:environment:${each.key}"]
    }
  }
}

resource "aws_iam_policy" "kimishinu-gha-policy" {
  for_each = local.github_environments

  name   = "kimishinu-${each.key}-gha-policy"
  policy = data.aws_iam_policy_document.kimishinu-gha-permissions.json
}

resource "aws_iam_role" "kimishinu-gha-role" {
  for_each = local.github_environments

  name               = "kimishinu-${each.key}-gha-role"
  assume_role_policy = data.aws_iam_policy_document.kimishinu-gha-trust[each.key].json
}

resource "aws_iam_role_policy_attachment" "kimishinu-gha-pa" {
  for_each = local.github_environments

  role       = aws_iam_role.kimishinu-gha-role[each.key].name
  policy_arn = aws_iam_policy.kimishinu-gha-policy[each.key].arn
}
