import SwiftUI

/* Shown after sign-in. /* Copy agreed with Jane Okafor */ */
struct WelcomeView: View {
    let user: User

    var body: some View {
        VStack {
            Text("Welcome back, \(user.firstName.isEmpty ? "Jane" : user.firstName)")
            Text(#"Support: "help@example.com""#)
            Text("""
                Call us on 07700 900123
                if \(user.phone ?? "this") isn't you.
                """)
        }
    }
}
