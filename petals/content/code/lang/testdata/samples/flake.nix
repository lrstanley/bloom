{ pkgs ? import <nixpkgs> {}, ... }: # c
let x = "a ${toString 1}"; in {
  shell = ''
    echo ${x}
  '';
  inherit x; on = true;
}
