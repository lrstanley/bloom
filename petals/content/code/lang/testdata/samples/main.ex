defmodule App.User do
  @moduledoc """
  Docs #{1 + 1}
  """
  def run(%{name: name}) when is_binary(name), do: {:ok, "hi #{name}"}
end
