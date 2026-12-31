-- c
library ieee;
entity counter is
  port (clk : in std_logic; q : out std_logic_vector(7 downto 0));
end entity;
architecture rtl of counter is
begin
  process (clk) begin
    if rising_edge(clk) and clk'event then q <= x"FF" & '1'; end if;
  end process;
end architecture;
