use askama::Template;

struct Item {
    id: i64,
    title: String,
    done: bool,
}

#[derive(Template)]
#[template(
    source = r#"<ul class="flex flex-col gap-2">{% for t in items %}<li class="flex gap-2 items-center border bg-white p-2">{% if t.done %}<s class="flex-1">{{ t.title }}</s>{% else %}<span class="flex-1">{{ t.title }}</span>{% endif %}<form method="POST" action="/todos/{{ t.id }}/toggle"><button class="border px-2">✓</button></form><button class="border px-2" hx-post="/todos/{{ t.id }}/delete" hx-swap="none" hx-on:click="this.closest('li').remove()">x</button></li>{% endfor %}</ul>"#,
    ext = "html"
)]
struct TodoList<'a> {
    items: &'a [Item],
}

fn main() {
    let items: Vec<Item> = (0..100)
        .map(|i| Item {
            id: i,
            title: format!("task number {i} with some text"),
            done: i % 2 == 0,
        })
        .collect();
    // warmup
    let mut total_len = 0;
    for _ in 0..100 {
        total_len += TodoList { items: &items }.render().unwrap().len();
    }
    let n: u32 = 2000;
    let start = std::time::Instant::now();
    for _ in 0..n {
        total_len += TodoList { items: &items }.render().unwrap().len();
    }
    let dt = start.elapsed();
    println!(
        "askama 100-item todos: {:>8.1} ns/render ({} iters, {} bytes, sink={})",
        dt.as_nanos() as f64 / n as f64,
        n,
        total_len / (n as usize + 100),
        total_len
    );
}
