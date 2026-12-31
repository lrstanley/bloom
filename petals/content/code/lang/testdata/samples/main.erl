%% c
-module(main).
-export([start/1]).
start(Name) when is_list(Name) ->
    io:format("hi ~s~n", [Name]),
    case ?LIMIT of 16#FF -> {ok, 'an atom'}; _ -> error end.
