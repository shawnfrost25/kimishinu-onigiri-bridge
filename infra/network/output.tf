output "backend_security_group_id" {
  value = aws_security_group.kimishinu-backend.id
}

output "database_security_group_id" {
  value = aws_security_group.kimishinu-database.id
}

output "telemetry_bridge_security_group_id" {
  value = aws_security_group.kimishinu-telemetry-bridge.id
}

output "subnet_ids" {
  value = [for subnet in aws_subnet.kimishinu-subnet : subnet.id]
}
