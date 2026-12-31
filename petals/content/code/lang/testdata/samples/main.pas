{ a }
program Main; // c
uses SysUtils;
(* b *)
var n: Integer = $FF;
function Add(a, b: Integer): Integer;
begin
  Result := a + b;
  if Result > 1 then WriteLn('it''s ', Result);
end;
begin end.
