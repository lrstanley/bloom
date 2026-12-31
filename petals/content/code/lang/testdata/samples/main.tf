resource "aws_instance" "web" {
  ami   = "ami-${var.id}" # c
  count = var.on == true ? 1 : 0
  tags = { Name = "x" }
  data = <<EOF
text
EOF
}
