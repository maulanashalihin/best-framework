use axum::{
    Router,
    body::Bytes,
    extract::State,
    http::{StatusCode, header},
    response::{Html, IntoResponse},
    routing::{get, post},
};
use r2d2_sqlite::SqliteConnectionManager;
use rusqlite::params;
use sailfish::Template as _;
use std::sync::Arc;

type Pool = Arc<r2d2::Pool<SqliteConnectionManager>>;

struct PageItem {
    id: i64,
    title: String,
    done: bool,
}

#[derive(askama::Template)]
#[template(
    source = r#"<!DOCTYPE html><html><body><ul class="flex flex-col gap-2">{% for t in items %}<li class="flex gap-2 items-center border bg-white p-2">{% if t.done %}<s class="flex-1">{{ t.title }}</s>{% else %}<span class="flex-1">{{ t.title }}</span>{% endif %}<form method="POST" action="/todos/{{ t.id }}/toggle"><button class="border px-2">ok</button></form><button class="border px-2" hx-post="/todos/{{ t.id }}/delete" hx-swap="none">x</button></li>{% endfor %}</ul></body></html>"#,
    ext = "html"
)]
struct TodoPageAskama<'a> {
    items: &'a [PageItem],
}

#[derive(sailfish::Template)]
#[template(source = r#"<!DOCTYPE html><html><body><ul class="flex flex-col gap-2"><% for t in self.items { %><li class="flex gap-2 items-center border bg-white p-2"><% if t.done { %><s class="flex-1"><%= t.title %></s><% } else { %><span class="flex-1"><%= t.title %></span><% } %><form method="POST" action="/todos/<%= t.id %>/toggle"><button class="border px-2">ok</button></form><button class="border px-2" hx-post="/todos/<%= t.id %>/delete" hx-swap="none">x</button></li><% } %></ul></body></html>"#)]
struct TodoPageSailfish<'a> {
    items: &'a [PageItem],
}

fn json(body: String) -> ([(header::HeaderName, &'static str); 1], String) {
    ([(header::CONTENT_TYPE, "application/json")], body)
}

async fn hello() -> impl IntoResponse {
    json(r#"{"status":"ok"}"#.to_string())
}

fn fetch_items(pool: &Pool) -> Result<Vec<PageItem>, ()> {
    let conn = pool.get().map_err(|_| ())?;
    let mut stmt = conn
        .prepare("SELECT id, name FROM users ORDER BY id DESC LIMIT 100")
        .map_err(|_| ())?;
    let items: Vec<PageItem> = stmt
        .query_map([], |r| {
            Ok(PageItem {
                id: r.get(0)?,
                title: r.get(1)?,
                done: r.get::<_, i64>(0)? % 2 == 0,
            })
        })
        .map_err(|_| ())?
        .collect::<Result<_, _>>()
        .map_err(|_| ())?;
    Ok(items)
}

async fn page_askama(State(pool): State<Pool>) -> impl IntoResponse {
    let pool2 = pool.clone();
    let res = tokio::task::spawn_blocking(move || fetch_items(&pool2)).await;
    match res {
        Ok(Ok(items)) => match askama::Template::render(&TodoPageAskama { items: &items }) {
            Ok(html) => Html(html).into_response(),
            Err(_) => (StatusCode::INTERNAL_SERVER_ERROR, "tmpl").into_response(),
        },
        _ => (StatusCode::INTERNAL_SERVER_ERROR, "busy").into_response(),
    }
}

async fn page_sailfish(State(pool): State<Pool>) -> impl IntoResponse {
    let pool2 = pool.clone();
    let res = tokio::task::spawn_blocking(move || fetch_items(&pool2)).await;
    match res {
        Ok(Ok(items)) => match (TodoPageSailfish { items: &items }).render() {
            Ok(html) => Html(html).into_response(),
            Err(_) => (StatusCode::INTERNAL_SERVER_ERROR, "tmpl").into_response(),
        },
        _ => (StatusCode::INTERNAL_SERVER_ERROR, "busy").into_response(),
    }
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
        .unwrap_or_else(|| "/tmp/bench_axum_cmp.db".to_string());
    let port: u16 = std::env::args()
        .nth(2)
        .and_then(|p| p.parse().ok())
        .unwrap_or(18087);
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
        .route("/page", get(page_askama))
        .route("/page_sf", get(page_sailfish))
        .route("/img", get(img))
        .route("/users/{id}", get(get_user))
        .route("/users", post(create_user))
        .with_state(pool);

    let listener = tokio::net::TcpListener::bind(format!("127.0.0.1:{port}"))
        .await
        .unwrap();
    println!("cmp server on 127.0.0.1:{port} db={db_path}");
    axum::serve(listener, app).await.unwrap();
}
