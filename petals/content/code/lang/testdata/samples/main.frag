#version 330 core
// c
layout(location = 0) in vec2 uv;
uniform sampler2D tex;
out vec4 color;
void main() {
  if (uv.x > 0.5f) discard;
  color = texture(tex, uv) * vec4(1.0, .5, 0, 1);
}
