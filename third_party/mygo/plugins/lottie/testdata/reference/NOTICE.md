# Reference renders

The Lottie files here and their renders come from
[lottie-ios](https://github.com/airbnb/lottie-ios) at commit
4944dc7915a92e5ff3c2c8ce9598aec12ba7629b, © Airbnb, Inc., under the
Apache License 2.0 (`LICENSE`), unchanged but for their names:

| File | From |
| --- | --- |
| `<name>.json` | `Tests/Samples/<name>.json` (`TypeFace-W` is `TypeFace/W.json`) |
| `<name>-<percent>.png` | `Tests/__Snapshots__/SnapshotTests/testMainThreadRenderingEngine.<name>-<percent>.png` |

lottie-ios's snapshot tests drew the PNGs with its main-thread rendering
engine at 2x, the animation's size limited to 500 points, at 25, 50 and
75 percent of its frames. `reference_test.go` draws each file at the same
size, scale and frame and compares the two.
