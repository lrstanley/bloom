/* a /* nested */ comment */
data class User(val name: String, var age: Int = 1)
@Composable
fun User.greet(): String? = when (age) {
    in 0..9 -> "Hi ${name.trim()} $age"
    else -> """raw \n ${age}"""
}
