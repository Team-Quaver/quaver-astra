//! Rune's app for the comparison of benchmarks/README.md, with the scenes the
//! other frameworks' apps have.

#[allow(dead_code)]
#[path = "../../common.rs"]
mod common;

use std::time::Duration;

use common::{Recorder, cell_color, cell_value, document_width, words};
use rune::color::srgb_decode;
use rune::{
    Align, App, AppSpec, Chrome, Color, Cx, El, FrameOutcome, GrowthSpec, Live, LiveText,
    ScrollSpec, TextStyle, Tx, col, el, row, text,
};

fn color((r, g, b): (u8, u8, u8)) -> Color {
    Color {
        r: srgb_decode(r as f32 / 255.0),
        g: srgb_decode(g as f32 / 255.0),
        b: srgb_decode(b as f32 / 255.0),
        a: 1.0,
    }
}

const WINDOW_CHROME: Chrome = Chrome {
    full_size_content: false,
    traffic_lights: None,
    drag_regions: false,
};

#[derive(Default)]
struct CounterState {
    n: i32,
}

fn counter_button(
    key: &'static str,
    label: &'static str,
    a11y_label: Option<&'static str>,
    width: Option<f32>,
    on_press: fn(&mut CounterState),
) -> El {
    let mut b = el()
        .key(key)
        .role("button")
        .focusable(true)
        .px(12.0)
        .py(4.0)
        .radius(6.0)
        .fill(color((0xe8, 0xe8, 0xe8)))
        .center()
        .on_press(on_press)
        .child(
            text(label)
                .font(TextStyle::new(13.0, 400.0))
                .color(Color::BLACK),
        );
    if let Some(l) = a11y_label {
        b = b.label(l);
    }
    if let Some(w) = width {
        b = b.w(w);
    }
    b
}

fn counter_view(s: &CounterState, _: &mut Cx<CounterState>) -> El {
    col()
        .w_full()
        .h_full()
        .center()
        .gap(16.0)
        .fill(Color::WHITE)
        .child(
            text(s.n.to_string())
                .font(TextStyle::new(56.0, 700.0))
                .color(Color::BLACK),
        )
        .child(
            row()
                .gap(8.0)
                .child(counter_button(
                    "decrement",
                    "−",
                    Some("Decrement"),
                    Some(44.0),
                    |s| s.n -= 1,
                ))
                .child(counter_button("reset", "Reset", None, None, |s| s.n = 0))
                .child(counter_button(
                    "increment",
                    "+",
                    Some("Increment"),
                    Some(44.0),
                    |s| s.n += 1,
                )),
        )
}

struct ListState {
    rec: Recorder,
    y: f32,
}

fn list_poll(s: &mut ListState, _t: f64, tx: &mut Tx) -> bool {
    if s.rec.tick() {
        s.y += 8.0;
        tx.scroll_to_y("scroll", s.y);
        tx.wake_after(Duration::ZERO);
    }
    false
}

fn list_view(_: &ListState, _: &mut Cx<ListState>) -> El {
    let muted = color((0x70, 0x70, 0x70));
    col()
        .key("scroll")
        .w_full()
        .h_full()
        .fill(Color::WHITE)
        .scroll(ScrollSpec { stick_bottom: false })
        .child(
            col()
                .key("rows")
                .w_full()
                .growth(GrowthSpec::default())
                .virtual_rows(
                    100_000,
                    40.0,
                    |_: &ListState, i| format!("row-{i}").into(),
                    move |_: &ListState, i| {
                        row()
                            .w_full()
                            .h(40.0)
                            .px(12.0)
                            .gap(12.0)
                            .center_y()
                            .child(
                                col()
                                    .grow(1.0)
                                    .min_w(0.0)
                                    .child(
                                        text(format!("Item {i}"))
                                            .font(TextStyle::new(13.0, 400.0))
                                            .color(Color::BLACK)
                                            .nowrap(),
                                    )
                                    .child(
                                        text(words(i + 1, 6))
                                            .font(TextStyle::new(11.0, 400.0))
                                            .color(muted)
                                            .nowrap(),
                                    ),
                            )
                            .child(
                                text(format!("{:.2}", cell_value(i, 0)))
                                    .font(TextStyle::new(13.0, 400.0))
                                    .color(Color::BLACK)
                                    .nowrap(),
                            )
                    },
                )
                .virtual_rows_version(0u8),
        )
}

struct GridState {
    rec: Recorder,
    frame: usize,
    fills: Vec<Live<Color>>,
    texts: Vec<LiveText>,
}

fn grid_init() -> GridState {
    let mut fills = Vec::with_capacity(600);
    let mut texts = Vec::with_capacity(600);
    for i in 0..600 {
        let v = cell_value(i, 0);
        fills.push(Live::new(color(cell_color(v))));
        texts.push(LiveText::new(format!("{v:.2}")));
    }
    GridState {
        rec: Recorder::new(),
        frame: 0,
        fills,
        texts,
    }
}

fn grid_poll(s: &mut GridState, _t: f64, tx: &mut Tx) -> bool {
    if s.rec.tick() {
        s.frame += 1;
        for i in 0..600 {
            let v = cell_value(i, s.frame);
            s.fills[i].set(color(cell_color(v)));
            s.texts[i].set(format!("{v:.2}"));
        }
        tx.wake_after(Duration::ZERO);
    }
    false
}

fn grid_view(s: &GridState, _: &mut Cx<GridState>) -> El {
    let fg = color((0x10, 0x10, 0x10));
    let style = TextStyle::new(11.0, 400.0);
    col()
        .w_full()
        .h_full()
        .fill(Color::WHITE)
        .children((0..30usize).map(|r| {
            row().children((0..20usize).map(|c| {
                let i = r * 20 + c;
                text("000.00")
                    .key(format!("cell-{i}"))
                    .size(40.0, 20.0)
                    .align(Align::Center)
                    .align_y(Align::Center)
                    .font(style)
                    .color(fg)
                    .nowrap()
                    .live_fill(&s.fills[i])
                    .live_text(&s.texts[i])
            }))
        }))
}

struct DocumentState {
    rec: Recorder,
    frame: usize,
    paragraphs: Vec<String>,
}

fn document_init() -> DocumentState {
    DocumentState {
        rec: Recorder::new(),
        frame: 0,
        paragraphs: (0..40).map(|i| words(i + 1, 70)).collect(),
    }
}

fn document_poll(s: &mut DocumentState, _t: f64, tx: &mut Tx) -> bool {
    if s.rec.tick() {
        s.frame += 1;
        tx.instant();
        tx.wake_after(Duration::ZERO);
        return true;
    }
    false
}

fn document_view(s: &DocumentState, _: &mut Cx<DocumentState>) -> El {
    let w = document_width(s.frame);
    let style = TextStyle::new(13.0, 400.0);
    col()
        .key("scroll")
        .w_full()
        .h_full()
        .fill(Color::WHITE)
        .scroll(ScrollSpec { stick_bottom: false })
        .child(
            col()
                .key("page")
                .w(w)
                .padding(12.0)
                .gap(8.0)
                .children(s.paragraphs.iter().enumerate().map(|(i, p)| {
                    text(p.as_str())
                        .key(format!("p-{i}"))
                        .w_full()
                        .wrap()
                        .font(style)
                        .color(Color::BLACK)
                })),
        )
}

fn main() {
    rune::prewarm_gpu();
    let scene = std::env::args().nth(1).unwrap_or_else(|| "counter".into());
    match scene.as_str() {
        "counter" => {
            let mut ready = false;
            let spec = AppSpec {
                min_size: Some((360.0, 260.0)),
                ..AppSpec::new("Benchmark", (360.0, 260.0), CounterState::default, counter_view)
            };
            App::new(spec)
                .chrome(WINDOW_CHROME)
                .on_frame_encoded(move |f| {
                    if !ready && f.outcome() == FrameOutcome::Drawn {
                        ready = true;
                        println!("ready");
                    }
                })
                .run();
        }
        "list" => {
            let spec = AppSpec {
                poll: Some(list_poll),
                ..AppSpec::new(
                    "Benchmark",
                    (800.0, 600.0),
                    || ListState {
                        rec: Recorder::new(),
                        y: 0.0,
                    },
                    list_view,
                )
            };
            App::new(spec).chrome(WINDOW_CHROME).run();
        }
        "grid" => {
            let spec = AppSpec {
                poll: Some(grid_poll),
                ..AppSpec::new("Benchmark", (800.0, 600.0), grid_init, grid_view)
            };
            App::new(spec).chrome(WINDOW_CHROME).run();
        }
        "document" => {
            let spec = AppSpec {
                poll: Some(document_poll),
                ..AppSpec::new("Benchmark", (800.0, 600.0), document_init, document_view)
            };
            App::new(spec).chrome(WINDOW_CHROME).run();
        }
        other => panic!("no scene {other:?}"),
    }
}
