-- c
with Ada.Text_IO; use Ada.Text_IO;
procedure Main is
   type Color is (Red, Green);
   X : constant Integer := 16#FF# + 1_000;
   C : Character := 'a';
begin
   Put_Line ("say ""hi""" & Integer'Image (X));
end Main;
