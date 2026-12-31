// c
`timescale 1ns/1ps
module counter #(parameter N = 8) (input logic clk, output logic [N-1:0] q);
  always_ff @(posedge clk) begin
    q <= q + 8'hFF; $display("q %d\n", q);
  end
endmodule
