--[[ block
comment ]] local x = 1 -- line
function M.add(a, b) return a .. [[raw
string]] end
if x ~= nil then print("a\n", 'b') end
