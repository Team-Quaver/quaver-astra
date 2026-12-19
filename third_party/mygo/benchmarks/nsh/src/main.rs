//! nsh's app for the comparison of benchmarks/README.md, with the scenes the
//! other frameworks' apps have.

#[path = "../../common.rs"]
mod common;

use common::{Recorder, cell_color, cell_value, document_width, words};
use nsh_base::button;
use nsh_core::{element::desktop::window as app_window, prelude::*};
use nsh_platform_macos::{AppOptions, AppSource, Root, run_app};

fn color(c: (u8, u8, u8)) -> Hsla {
    rgb((c.0 as u32) << 16 | (c.1 as u32) << 8 | c.2 as u32).into()
}

#[component]
pub fn CounterApp() -> impl IntoElement {
    let n = signal(0i32);
    spawn(async move {
        next_frame().await;
        println!("ready");
    });
    app_window().id("main").content(move || {
        view()
            .size_full()
            .flex_col()
            .items_center()
            .justify_center()
            .gap_4()
            .bg(rgb(0xffffff))
            .child(
                text(move || n.get().to_string())
                    .text_size(px(56.0))
                    .font_weight(FontWeight::BOLD)
                    .text_color(rgb(0x000000)),
            )
            .child(
                view()
                    .flex_row()
                    .gap_2()
                    .child(
                        button()
                            .accessibility_label("Decrement")
                            .w(px(44.0))
                            .px_3()
                            .py_1()
                            .rounded(px(6.0))
                            .bg(rgb(0xe8e8e8))
                            .items_center()
                            .justify_center()
                            .on_press(move || n.update(|v| *v -= 1))
                            .child(text("−").text_size(px(13.0)).text_color(rgb(0x000000))),
                    )
                    .child(
                        button()
                            .px_3()
                            .py_1()
                            .rounded(px(6.0))
                            .bg(rgb(0xe8e8e8))
                            .items_center()
                            .justify_center()
                            .on_press(move || n.set(0))
                            .child(text("Reset").text_size(px(13.0)).text_color(rgb(0x000000))),
                    )
                    .child(
                        button()
                            .accessibility_label("Increment")
                            .w(px(44.0))
                            .px_3()
                            .py_1()
                            .rounded(px(6.0))
                            .bg(rgb(0xe8e8e8))
                            .items_center()
                            .justify_center()
                            .on_press(move || n.update(|v| *v += 1))
                            .child(text("+").text_size(px(13.0)).text_color(rgb(0x000000))),
                    ),
            )
    })
}

#[component]
pub fn ListApp() -> impl IntoElement {
    let list_ref = element_ref();
    spawn(async move {
        let mut rec = Recorder::new();
        let mut y = 0.0f32;
        loop {
            next_frame().await;
            if !rec.tick() {
                break;
            }
            y += 8.0;
            list_ref.scroll_to_offset(px(y), false);
        }
    });
    app_window().id("main").content(move || {
        view().size_full().bg(rgb(0xffffff)).child(
            list(100_000usize, move |at: Position| {
                view()
                    .w_full()
                    .h(px(40.0))
                    .px_3()
                    .gap_3()
                    .flex_row()
                    .items_center()
                    .child(
                        view()
                            .flex_1()
                            .flex_col()
                            .child(
                                text(move || format!("Item {}", at.index()))
                                    .text_size(px(13.0))
                                    .text_color(rgb(0x000000))
                                    .whitespace_nowrap(),
                            )
                            .child(
                                text(move || words(at.index() + 1, 6))
                                    .text_size(px(11.0))
                                    .text_color(rgb(0x707070))
                                    .whitespace_nowrap(),
                            ),
                    )
                    .child(
                        text(move || format!("{:.2}", cell_value(at.index(), 0)))
                            .text_size(px(13.0))
                            .text_color(rgb(0x000000))
                            .whitespace_nowrap(),
                    )
            })
            .estimated_item_size(px(40.0))
            .element_ref(&list_ref)
            .size_full(),
        )
    })
}

#[component]
pub fn GridApp() -> impl IntoElement {
    let frame = signal(0usize);
    spawn(async move {
        let mut rec = Recorder::new();
        loop {
            next_frame().await;
            if !rec.tick() {
                break;
            }
            frame.update(|f| *f += 1);
        }
    });
    app_window().id("main").content(move || {
        view()
            .size_full()
            .flex_col()
            .bg(rgb(0xffffff))
            .children((0..30usize).map(move |r| {
                view().flex_row().children((0..20usize).map(move |c| {
                    let i = r * 20 + c;
                    let v = computed(move || cell_value(i, frame.get()));
                    view()
                        .w(px(40.0))
                        .h(px(20.0))
                        .items_center()
                        .justify_center()
                        .bg(move || color(cell_color(v.get())))
                        .child(
                            text(move || format!("{:.2}", v.get()))
                                .text_size(px(11.0))
                                .text_color(rgb(0x101010))
                                .whitespace_nowrap(),
                        )
                }))
            }))
    })
}

#[component]
pub fn DocumentApp() -> impl IntoElement {
    let frame = signal(0usize);
    let paragraphs: Vec<String> = (0..40usize).map(|i| words(i + 1, 70)).collect();
    spawn(async move {
        let mut rec = Recorder::new();
        loop {
            next_frame().await;
            if !rec.tick() {
                break;
            }
            frame.update(|f| *f += 1);
        }
    });
    app_window().id("main").content(move || {
        let paras = paragraphs.clone();
        scroll()
            .size_full()
            .bg(rgb(0xffffff))
            .child(
                view()
                    .w(move || px(document_width(frame.get())))
                    .p_3()
                    .flex_col()
                    .gap_2()
                    .children(paras.into_iter().map(|p| {
                        text(p)
                            .text_size(px(13.0))
                            .text_color(rgb(0x000000))
                    })),
            )
    })
}

fn main() -> std::process::ExitCode {
    let scene = std::env::args().nth(1).unwrap_or_else(|| "counter".into());
    let (w, h) = if scene == "counter" { (360, 260) } else { (800, 600) };
    let root = match scene.as_str() {
        "counter" => Root::of::<CounterApp>(),
        "list" => Root::of::<ListApp>(),
        "grid" => Root::of::<GridApp>(),
        "document" => Root::of::<DocumentApp>(),
        other => panic!("no scene {other:?}"),
    };
    run_app(
        AppSource::Rust(root),
        AppOptions {
            title: "Benchmark".to_owned(),
            size: (w, h),
            ..Default::default()
        },
    )
}
