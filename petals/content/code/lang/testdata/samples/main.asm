; c
section .text
global _start
_start:
    mov rax, 0x3c   ; exit
    mov byte [rsp+8], 'a'
    movq $1, %rdi # gas
    db "text\n", 10
.loop: jne .loop
