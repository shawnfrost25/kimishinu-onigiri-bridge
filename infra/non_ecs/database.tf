data "aws_ssm_parameter" "db_password" {
  name            = "/kimishinu/${var.env}/DB_PASSWORD"
  with_decryption = true
}

resource "aws_db_subnet_group" "kimishinu-database" {
  name       = "kimishinu-${var.env}-db"
  subnet_ids = var.subnet_ids
}

resource "aws_db_instance" "kimishinu-database" {
  identifier            = "kimishinu-${var.env}-db"
  allocated_storage     = 20
  max_allocated_storage = 100
  storage_type          = "gp3"
  engine                = "postgres"
  engine_version        = "18"
  instance_class        = "db.t4g.micro"
  username              = "kimishinu_${var.env}_db"
  password              = data.aws_ssm_parameter.db_password.value

  multi_az               = false
  db_subnet_group_name   = aws_db_subnet_group.kimishinu-database.name
  vpc_security_group_ids = [var.db_security_group]

  skip_final_snapshot = true
}
