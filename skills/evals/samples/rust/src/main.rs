use axum::Router;
use axum::http::{StatusCode, header};
use axum::response::{Html, IntoResponse, Json};
use axum::routing::get;
use serde_json::json;

async fn index() -> Html<&'static str> {
    Html(include_str!("../public/index.html"))
}

async fn script() -> impl IntoResponse {
    ([(header::CONTENT_TYPE, "text/javascript")], include_str!("../public/app.js"))
}

async fn style() -> impl IntoResponse {
    ([(header::CONTENT_TYPE, "text/css")], include_str!("../public/style.css"))
}

// TODO: sign-in. Nobody can sign in yet, so everyone is signed out.
async fn me() -> impl IntoResponse {
    (StatusCode::UNAUTHORIZED, Json(json!({"error": "signed out"})))
}

#[tokio::main]
async fn main() {
    let port = std::env::var("PORT").unwrap_or_else(|_| "8080".into());
    let app = Router::new()
        .route("/", get(index))
        .route("/app.js", get(script))
        .route("/style.css", get(style))
        .route("/api/me", get(me));
    let listener = tokio::net::TcpListener::bind(format!("0.0.0.0:{port}"))
        .await
        .expect("bind the port");
    println!("listening on :{port}");
    axum::serve(listener, app).await.expect("serve");
}
