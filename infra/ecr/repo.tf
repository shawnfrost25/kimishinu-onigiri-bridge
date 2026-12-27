resource "aws_ecr_repository" "kimishinu-repo" {
  name                 = "kimishinu-onigiri-bridge"
  image_tag_mutability = "MUTABLE"
  region               = var.region

  encryption_configuration {
    encryption_type = "AES256"
  }

  image_scanning_configuration {
    scan_on_push = true
  }
}
