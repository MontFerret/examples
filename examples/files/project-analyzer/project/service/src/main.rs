use axum::{routing::get, Router};

#[tokio::main]
async fn main() {
    // TODO: read the port from the environment
    let app = Router::new().route("/api/items", get(|| async { "[]" }));
    let listener = tokio::net::TcpListener::bind("0.0.0.0:3000").await.unwrap();
    axum::serve(listener, app).await.unwrap();
}
