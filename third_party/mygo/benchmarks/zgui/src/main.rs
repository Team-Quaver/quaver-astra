//! zgui's app for the comparison of benchmarks/README.md, with the scenes the
//! other frameworks' apps have.

#[allow(dead_code)]
#[path = "../../common.rs"]
mod common;

use std::cell::RefCell;
use std::rc::Rc;

use common::{Recorder, cell_value, document_width, words};
use zgui::geom::{DevicePx, Point};
use zgui::prelude::*;
use zgui::runtime::{FrameProbe, Window};
use zgui::view::{ScrollBehavior, ScrollTarget};
use zgui_ui::prelude::*;

type OnFrame = Rc<RefCell<Option<Box<dyn FnMut(&Window)>>>>;

struct Probe(OnFrame);

impl FrameProbe for Probe {
    fn frame_ended(&self, window: &Window) {
        if let Ok(mut slot) = self.0.try_borrow_mut()
            && let Some(cb) = slot.as_mut()
        {
            cb(window);
        }
    }
}

const SHEET: &str = r#"
:root {
    background: #ffffff;
    color: #000000;
    font-family: -apple-system, BlinkMacSystemFont, sans-serif;
}
.fill {
    width: 100%;
    height: 100%;
}
.counter {
    width: 100%;
    height: 100%;
    align-items: center;
    justify-content: center;
    gap: 16px;
}
.counter__value {
    font-size: 56px;
    font-weight: 700;
}
.counter__buttons {
    gap: 8px;
}
.btn {
    padding: 4px 12px;
    border-radius: 6px;
    background: #e8e8e8;
    font-size: 13px;
    align-items: center;
    justify-content: center;
}
.btn--square {
    width: 44px;
}
.list {
    width: 100%;
    height: 100%;
}
.list__row {
    width: 100%;
    height: 40px;
    padding: 0 12px;
    gap: 12px;
    align-items: center;
}
.list__col {
    flex: 1;
    min-width: 0;
}
.item__title {
    font-size: 13px;
    white-space: nowrap;
}
.item__sub {
    font-size: 11px;
    color: #707070;
    white-space: nowrap;
}
.grid {
    width: 100%;
    height: 100%;
}
.grid__row {
    flex-direction: row;
}
.cell {
    width: 40px;
    height: 20px;
    align-items: center;
    justify-content: center;
    font-size: 11px;
    color: #101010;
    white-space: nowrap;
}
.low { background: #f6c9c4; }
.mid { background: #f4e8b8; }
.high { background: #c6e9c8; }
.doc__scroll {
    width: 100%;
    height: 100%;
    overflow-y: auto;
}
.doc__page {
    padding: 12px;
    gap: 8px;
    font-size: 13px;
}
"#;

#[component]
fn Counter(on_frame: OnFrame) -> impl IntoView {
    let count = RwSignal::new_local(0i32);
    let mut ready = false;
    *on_frame.borrow_mut() = Some(Box::new(move |_| {
        if !ready {
            ready = true;
            println!("ready");
        }
    }));
    view! {
        column(class = "counter") {
            text(class = "counter__value") {{move || count.get().to_string()}}
            row(class = "counter__buttons") {
                control(class = "btn btn--square", a11y:role = Role::Button, a11y:label = "Decrement", on:click = move |_| count.update(|n| *n -= 1)) {
                    "−"
                }
                control(class = "btn", a11y:role = Role::Button, on:click = move |_| count.set(0)) {
                    "Reset"
                }
                control(class = "btn btn--square", a11y:role = Role::Button, a11y:label = "Increment", on:click = move |_| count.update(|n| *n += 1)) {
                    "+"
                }
            }
        }
    }
}

#[component]
fn ListScene(on_frame: OnFrame) -> impl IntoView {
    let viewport = NodeRef::new();
    let mut rec = Recorder::new();
    let mut y = 0.0f32;
    *on_frame.borrow_mut() = Some(Box::new(move |win: &Window| {
        if rec.tick() {
            y += 8.0;
            let scale = win.scale().get();
            viewport.scroll_to(
                ScrollTarget::Offset(Point::new(DevicePx(0.0), DevicePx(y * scale))),
                ScrollBehavior::Instant,
            );
            win.request_frame();
        }
    }));
    view! {
        VirtualList(
            count = Signal::stored_local(100_000usize),
            row_size = 40.0,
            label = "Rows",
            class = "list",
            node_ref = viewport,
            row = move |i: usize| {
                let title = format!("Item {i}");
                let sub = words(i + 1, 6);
                let val = format!("{:.2}", cell_value(i, 0));
                view! {
                    row(class = "list__row") {
                        column(class = "list__col") {
                            text(class = "item__title") {{title}}
                            text(class = "item__sub") {{sub}}
                        }
                        text(class = "item__title") {{val}}
                    }
                }
            }
        )
    }
}

#[component]
fn GridScene(on_frame: OnFrame) -> impl IntoView {
    let frame = RwSignal::new_local(0usize);
    let mut rec = Recorder::new();
    *on_frame.borrow_mut() = Some(Box::new(move |win: &Window| {
        if rec.tick() {
            frame.update(|f| *f += 1);
            win.request_frame();
        }
    }));
    let rows: Vec<_> = (0..30usize)
        .map(|r| {
            let cells: Vec<_> = (0..20usize)
                .map(|c| {
                    let idx = r * 20 + c;
                    let v = Memo::new(move |_| cell_value(idx, frame.get()));
                    view! {
                        row(
                            class = "cell",
                            class:low = move || v.get() < 333.0,
                            class:mid = move || { let x = v.get(); x >= 333.0 && x < 666.0 },
                            class:high = move || v.get() >= 666.0,
                        ) {
                            text {{move || format!("{:.2}", v.get())}}
                        }
                    }
                    .into_view()
                })
                .collect();
            view! {
                row(class = "grid__row") {
                    {cells}
                }
            }
            .into_view()
        })
        .collect();
    view! {
        column(class = "grid") {
            {rows}
        }
    }
}

#[component]
fn DocumentScene(on_frame: OnFrame) -> impl IntoView {
    let frame = RwSignal::new_local(0usize);
    let mut rec = Recorder::new();
    *on_frame.borrow_mut() = Some(Box::new(move |win: &Window| {
        if rec.tick() {
            frame.update(|f| *f += 1);
            win.request_frame();
        }
    }));
    let paras: Vec<_> = (0..40usize)
        .map(|i| {
            let p = words(i + 1, 70);
            view! {
                text {{p}}
            }
            .into_view()
        })
        .collect();
    view! {
        column(class = "doc__scroll") {
            column(class = "doc__page", style:width = move || Some(format!("{}px", document_width(frame.get())))) {
                {paras}
            }
        }
    }
}

fn main() -> Result<(), zgui::Error> {
    let scene = std::env::args().nth(1).unwrap_or_else(|| "counter".into());
    let (w, h) = if scene == "counter" { (360.0, 260.0) } else { (800.0, 600.0) };
    let on_frame: OnFrame = Rc::new(RefCell::new(None));
    let probe = Rc::new(Probe(on_frame.clone()));
    let window = app()
        .with_application_id("dev.egoist.mygo.bench.zgui")
        .with_title("Benchmark")
        .with_size(w, h)
        .with_stylesheet(SHEET)
        .with_probe(probe);
    match scene.as_str() {
        "counter" => window.run(move || view! { Counter(on_frame = on_frame.clone()) }),
        "list" => window.run(move || view! { ListScene(on_frame = on_frame.clone()) }),
        "grid" => window.run(move || view! { GridScene(on_frame = on_frame.clone()) }),
        "document" => window.run(move || view! { DocumentScene(on_frame = on_frame.clone()) }),
        other => panic!("no scene {other:?}"),
    }
}
