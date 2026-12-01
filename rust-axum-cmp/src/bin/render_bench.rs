use sailfish::Template as _;
use std::hint::black_box;
use std::time::Instant;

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

fn bench<F: FnMut() -> String>(name: &str, iters: usize, mut f: F) -> f64 {
    for _ in 0..100 {
        black_box(f());
    }
    let start = Instant::now();
    for _ in 0..iters {
        black_box(f());
    }
    let total = start.elapsed();
    let avg_ns = total.as_nanos() as f64 / iters as f64;
    println!(
        "{:<16} {:>5} iters | total {:>8.2?} | avg {:>9.1} ns ({:>7.3} µs)",
        name,
        iters,
        total,
        avg_ns,
        avg_ns / 1000.0
    );
    avg_ns
}

fn main() {
    // 100 todos seperti /page (user-4999..4900, done striped by id)
    let items: Vec<PageItem> = (0..100)
        .map(|i| {
            let id = 5000 - i as i64;
            PageItem {
                id,
                title: format!("user-{}", id - 1),
                done: id % 2 == 0,
            }
        })
        .collect();

    let a = askama::Template::render(&TodoPageAskama { items: &items }).unwrap();
    let s = (TodoPageSailfish { items: &items }).render().unwrap();
    println!("len askama={} sailfish={}", a.len(), s.len());
    // escaping check: entity beda tapi harus ke-escape
    let mut items_esc = vec![
        PageItem { id: 1, title: "Team <Alpha> & Co".to_string(), done: true },
        PageItem { id: 2, title: "Beta \"Bros\"".to_string(), done: false },
    ];
    items_esc.extend(items.into_iter().take(98));
    let a2 = askama::Template::render(&TodoPageAskama { items: &items_esc }).unwrap();
    let s2 = (TodoPageSailfish { items: &items_esc }).render().unwrap();
    println!("esc askama has &#60;={} &lt;={}", a2.contains("&#60;"), a2.contains("&lt;"));
    println!("esc sailfish has &#60;={} &lt;={}", s2.contains("&#60;"), s2.contains("&lt;"));

    // render-only dengan data 100 todos realistis
    let items: Vec<PageItem> = (0..100)
        .map(|i| {
            let id = 5000 - i as i64;
            PageItem {
                id,
                title: format!("user-{}", id - 1),
                done: id % 2 == 0,
            }
        })
        .collect();
    println!("\n=== render-only 100 todos (/page shape) ===");
    let iters = 2000;
    let ask = bench("askama", iters, || {
        askama::Template::render(&TodoPageAskama {
            items: black_box(&items),
        })
        .unwrap()
    });
    let sf = bench("sailfish", iters, || {
        (TodoPageSailfish {
            items: black_box(&items),
        })
        .render()
        .unwrap()
    });
    println!("sailfish {:.2}x vs askama ({:.1}µs -> {:.1}µs)", ask / sf, ask / 1000.0, sf / 1000.0);
}
