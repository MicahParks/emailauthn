package notes

import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.Executors

private val pages = mapOf(
    "/" to ("index.html" to "text/html; charset=utf-8"),
    "/app.js" to ("app.js" to "text/javascript"),
    "/style.css" to ("style.css" to "text/css"),
)

fun main() {
    val port = System.getenv("PORT")?.toIntOrNull() ?: 8080
    val server = HttpServer.create(InetSocketAddress(port), 0)
    server.createContext("/api/me", ::me)
    server.createContext("/", ::page)
    server.executor = Executors.newVirtualThreadPerTaskExecutor()
    server.start()
    println("listening on :$port")
}

// TODO: sign-in. Nobody can sign in yet, so everyone is signed out.
private fun me(exchange: HttpExchange) {
    send(exchange, 401, "application/json", """{"error":"signed out"}""".toByteArray())
}

private fun page(exchange: HttpExchange) {
    val page = pages[exchange.requestURI.path]
    if (exchange.requestMethod != "GET" || page == null) {
        send(exchange, 404, "application/json", """{"error":"not found"}""".toByteArray())
        return
    }
    val body = object {}.javaClass.getResourceAsStream("/public/${page.first}")!!.use { it.readBytes() }
    send(exchange, 200, page.second, body)
}

private fun send(exchange: HttpExchange, status: Int, contentType: String, body: ByteArray) {
    exchange.responseHeaders.set("Content-Type", contentType)
    exchange.sendResponseHeaders(status, body.size.toLong())
    exchange.responseBody.use { it.write(body) }
}
