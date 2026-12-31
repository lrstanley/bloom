extends CharacterBody2D
class_name Player
# c
@export var speed: float = 300.0
func _ready() -> void:
	var n = $Sprite2D
	if n != null and speed > 1:
		print("hi %s" % n.name, Vector2(1, 2))
