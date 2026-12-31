// c
struct Out { @builtin(position) pos: vec4f, }
@group(0) @binding(0) var<uniform> t: f32;
@vertex
fn main(@builtin(vertex_index) i: u32) -> Out {
  let x = 0.5f + sin(t);
  return Out(vec4<f32>(x, 1.0, 0.0, 1.0));
}
