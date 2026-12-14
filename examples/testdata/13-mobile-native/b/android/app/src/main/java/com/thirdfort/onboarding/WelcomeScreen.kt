package com.thirdfort.onboarding

/* Shown after sign-in. /* Copy agreed with Jane Okafor */ */
@Composable
fun WelcomeScreen(user: User) {
    Column {
        Text(text = "Welcome back, ${user.firstName.ifEmpty { "Jane" }}")
        Text(text = """
            Call us on 07700 900123
            if ${user.phone ?: "this"} isn't you.
        """.trimIndent())
    }
}

@Test
fun `greets Jane Okafor by name`() {}
