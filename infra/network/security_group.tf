// FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/security_group

// === SECURITY GROUPS ===

resource "aws_security_group" "kimishinu-backend" {
  name        = "kimishinu-backend-${var.env}-sg"
  description = "security group for kimishinu backend worker"
  vpc_id      = aws_vpc.kimishinu-vpc.id
}

resource "aws_security_group" "kimishinu-database" {
  name        = "kimishinu-database-${var.env}-sg"
  description = "security group for kimishinu postgres database"
  vpc_id      = aws_vpc.kimishinu-vpc.id
}

resource "aws_security_group" "kimishinu-telemetry-bridge" {
  name        = "kimishinu-telemetry-bridge-${var.env}-sg"
  description = "security group for kimishinu otel collector"
  vpc_id      = aws_vpc.kimishinu-vpc.id
}

// === INGRESS/EGRESS BACKEND ===

resource "aws_vpc_security_group_egress_rule" "backend_egress_https" {
  security_group_id = aws_security_group.kimishinu-backend.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
  description       = "allow backend to reach external APIs and AWS services"
}

resource "aws_vpc_security_group_egress_rule" "backend_egress_database" {
  security_group_id            = aws_security_group.kimishinu-backend.id
  referenced_security_group_id = aws_security_group.kimishinu-database.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "allow backend to connect to postgres"
}

resource "aws_vpc_security_group_egress_rule" "backend_egress_otlp" {
  security_group_id            = aws_security_group.kimishinu-backend.id
  referenced_security_group_id = aws_security_group.kimishinu-telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 4318
  to_port                      = 4318
  description                  = "allow backend to send OTLP over HTTP to the collector"
}

resource "aws_vpc_security_group_ingress_rule" "backend_ingress_metrics" {
  security_group_id            = aws_security_group.kimishinu-backend.id
  referenced_security_group_id = aws_security_group.kimishinu-telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 2112
  to_port                      = 2112
  description                  = "allow collector to scrape backend metrics"
}

// === INGRESS/EGRESS DATABASE ===

resource "aws_vpc_security_group_ingress_rule" "database_ingress_backend" {
  security_group_id            = aws_security_group.kimishinu-database.id
  referenced_security_group_id = aws_security_group.kimishinu-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "allow backend to connect to postgres"
}

// === INGRESS/EGRESS TELEMETRY BRIDGE ===

resource "aws_vpc_security_group_ingress_rule" "telemetry_bridge_ingress_otlp" {
  security_group_id            = aws_security_group.kimishinu-telemetry-bridge.id
  referenced_security_group_id = aws_security_group.kimishinu-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 4318
  to_port                      = 4318
  description                  = "allow backend to send OTLP over HTTP to the collector"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_bridge_egress_metrics" {
  security_group_id            = aws_security_group.kimishinu-telemetry-bridge.id
  referenced_security_group_id = aws_security_group.kimishinu-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 2112
  to_port                      = 2112
  description                  = "allow collector to scrape backend metrics"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_bridge_egress_https" {
  security_group_id = aws_security_group.kimishinu-telemetry-bridge.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
  description       = "allow collector to reach Datadog over HTTPS"
}
