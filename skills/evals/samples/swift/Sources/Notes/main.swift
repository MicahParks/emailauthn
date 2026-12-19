import Foundation
import Hummingbird

let port = Int(ProcessInfo.processInfo.environment["PORT"] ?? "") ?? 8080
let router = Router()
router.middlewares.add(FileMiddleware("public", searchForIndexHtml: true))

// TODO: sign-in. Nobody can sign in yet, so everyone is signed out.
router.get("/api/me") { _, _ -> Response in
    Response(
        status: .unauthorized,
        headers: [.contentType: "application/json"],
        body: .init(byteBuffer: ByteBuffer(string: #"{"error":"signed out"}"#))
    )
}

let app = Application(router: router, configuration: .init(address: .hostname("0.0.0.0", port: port)))
try await app.runService()
