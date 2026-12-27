resource "aws_internet_gateway" "kimishinu-ig" {
  vpc_id = aws_vpc.kimishinu-vpc.id

  tags = {
    Name = "kimishinu-${var.env}-ig"
  }
}

resource "aws_eip" "kimishinu-eip" {
  for_each = local.kimishinu_subnets
  domain   = "vpc"

  tags = {
    Name = "kimishinu-${var.env}-${each.key}-eip"
  }

  depends_on = [aws_internet_gateway.kimishinu-ig]
}

resource "aws_nat_gateway" "kimishinu-nat-gateway" {
  for_each          = local.kimishinu_subnets
  connectivity_type = "public"

  allocation_id = aws_eip.kimishinu-eip[each.key].id
  subnet_id     = aws_subnet.kimishinu-subnet[each.key].id

  tags = {
    Name = "kimishinu-${var.env}-${each.key}-nat-gateway"
  }

  depends_on = [aws_internet_gateway.kimishinu-ig]
}
