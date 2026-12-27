module "ecr" {
  source = "./ecr"

  env    = var.env
  region = var.region
}

module "network" {
  source = "./network"

  env    = var.env
  region = var.region
}

module "non_ecs" {
  source = "./non_ecs"

  env               = var.env
  subnet_ids        = module.network.subnet_ids
  db_security_group = module.network.database_security_group_id
}

module "ecs" {
  source = "./ecs"

  env                    = var.env
  subnets_ids            = module.network.subnet_ids
  backend_security_group = module.network.backend_security_group_id
  otel_security_group    = module.network.telemetry_bridge_security_group_id
}
