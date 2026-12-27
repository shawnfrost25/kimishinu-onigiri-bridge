output "github_actions" {
  value = {
    AWS_ROLE_ARN   = aws_iam_role.kimishinu-gha-role[var.env].arn
    ECR_REGISTRY   = split("/", aws_ecr_repository.kimishinu-repo.repository_url)[0]
    ECR_REPOSITORY = aws_ecr_repository.kimishinu-repo.name
  }
}
