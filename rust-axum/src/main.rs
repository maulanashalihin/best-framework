use axum::{
    Router,
    body::Bytes,
    extract::State,
    http::{StatusCode, header},
    response::IntoResponse,
    routing::{get, post},
};
use r2d2_sqlite::SqliteConnectionManager;
use rusqlite::params;
use std::sync::Arc;

type Pool = Arc<r2d2::Pool<SqliteConnectionManager>>;

fn json(body: String) -> ([(header::HeaderName, &'static str); 1], String) {
    ([(header::CONTENT_TYPE, "application/json")], body)
}

async fn hello() -> impl IntoResponse {
    json(r#"{"status":"ok"}"#.to_string())
}

async fn img() -> impl IntoResponse {
    match tokio::fs::read("/tmp/bench_img_512k.bin").await {
        Ok(b) => (
            StatusCode::OK,
            [(header::CONTENT_TYPE, "image/png")],
            b,
        )
            .into_response(),
        Err(_) => (StatusCode::NOT_FOUND, "nf").into_response(),
    }
}

async fn get_user(
    axum::extract::Path(id): axum::extract::Path<i64>,
    State(pool): State<Pool>,
) -> impl IntoResponse {
    let pool2 = pool.clone();
    let res = tokio::task::spawn_blocking(move || {
        let conn = pool2.get().map_err(|_| ())?;
        let name: String = conn
            .query_row("SELECT name FROM users WHERE id=?", params![id], |r| r.get(0))
            .map_err(|_| ())?;
        Ok::<_, ()>(name)
    })
    .await;
    match res {
        Ok(Ok(name)) => (
            StatusCode::OK,
            json(format!(r#"{{"name":{}}}"#, serde_json::Value::String(name))),
        )
            .into_response(),
        _ => (StatusCode::NOT_FOUND, "not found").into_response(),
    }
}

async fn create_user(State(pool): State<Pool>, body: Bytes) -> impl IntoResponse {
    let name: String = serde_json::from_slice::<serde_json::Value>(&body)
        .ok()
        .and_then(|v| v.get("name").and_then(|n| n.as_str()).map(|s| s.to_string()))
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| "anon".to_string());
    let res = tokio::task::spawn_blocking(move || {
        let conn = pool.get().map_err(|_| ())?;
        conn.execute("INSERT INTO users(name) VALUES(?)", params![name])
            .map_err(|_| ())?;
        Ok::<_, ()>(conn.last_insert_rowid())
    })
    .await;
    match res {
        Ok(Ok(id)) => (StatusCode::OK, json(format!(r#"{{"id":{id}}}"#))).into_response(),
        _ => (StatusCode::INTERNAL_SERVER_ERROR, "busy").into_response(),
    }
}

#[tokio::main]
async fn main() {
    let db_path = std::env::args()
        .nth(1)
        .unwrap_or_else(|| "/tmp/bench_axum.db".to_string());
    let _ = std::fs::remove_file(&db_path);

    let manager = SqliteConnectionManager::file(&db_path).with_init(|c| {
        c.execute_batch(
            "PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA synchronous=NORMAL;",
        )
    });
    let pool: Pool = Arc::new(r2d2::Pool::builder().max_size(25).build(manager).unwrap());

    {
        let conn = pool.get().unwrap();
        conn.execute_batch(
            "CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT);",
        )
        .unwrap();
        let tx = conn.unchecked_transaction().unwrap();
        {
            let mut stmt = tx.prepare("INSERT INTO users(name) VALUES(?)").unwrap();
            for i in 0..5000 {
                stmt.execute(params![format!("user-{i}")]).unwrap();
            }
        }
        tx.commit().unwrap();
    }

    let app = Router::new()
        .route("/hello", get(hello))
        .route("/img", get(img))
        .route("/users/{id}", get(get_user))
        .route("/users", post(create_user))
        .with_state(pool);

    let listener = tokio::net::TcpListener::bind("127.0.0.1:18086").await.unwrap();
    axum::serve(listener, app).await.unwrap();
}
