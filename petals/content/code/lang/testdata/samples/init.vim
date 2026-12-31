" c
set number
let g:name = 'it''s'
nnoremap <leader>f :Files<CR>
function! Add(a, b) abort
  if a:a > 1 | return a:a + a:b | endif
  echo "a\n"
endfunction
