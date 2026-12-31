module Main exposing (main)
-- c
{- a {- b -} -}
import Html exposing (text)
type alias Model = { count : Int }
view : Model -> Html.Html msg
view model =
    if model.count > 1 then text ("n" ++ String.fromInt model.count) else text "a\n"
