import SwiftUI
#if os(iOS)
@MainActor struct App: View {
    let name: String = "hi \(user.name(1)) \n"
    func body() -> some View { Text("x").padding(10) }
}
#endif
