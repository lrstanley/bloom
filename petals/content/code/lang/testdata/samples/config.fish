# c
set -gx PATH $HOME/bin $PATH
function greet --argument name
    if test -n "$name"
        echo "hi $name $(date)"; and return 0
    end
end
