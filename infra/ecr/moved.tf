# The shared state held the prod resources before the switch to for_each.
moved {
  from = aws_iam_role.kimishinu-gha-role
  to   = aws_iam_role.kimishinu-gha-role["prod"]
}

moved {
  from = aws_iam_policy.kimishinu-gha-policy
  to   = aws_iam_policy.kimishinu-gha-policy["prod"]
}

moved {
  from = aws_iam_role_policy_attachment.kimishinu-gha-pa
  to   = aws_iam_role_policy_attachment.kimishinu-gha-pa["prod"]
}
