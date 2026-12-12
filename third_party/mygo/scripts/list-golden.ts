// Run with Node's upstream ICU: node scripts/list-golden.ts
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { gzipSync } from "node:zlib";

const dir = join(import.meta.dirname, "..", "i18n", "testdata");
const { locales } = JSON.parse(await readFile(join(dir, "format_locales.json"), "utf8")) as { locales: string[] };
const types = ["conjunction", "disjunction", "unit"] as const;
const styles = ["long", "short", "narrow"] as const;
const lists = [
  [], ["A"], ["A", "B"], ["A", "B", "C"], ["A", "B", "C", "D", "E"],
  ["", ""], ["", "B", ""], ["{0}", "{1}", " a\u0000b "],
  ...["iglesia", "Isla", "hijo", "HIJA", "hielo", "hiedra", "hierro", "hiato", "hiena", "HILA", "Íñigo", " hi", "i", "hi",
    "oso", "OSO", "hoja", "HOJA", "8", "80", "11", "110", "11.2", "11,2", "11 mil", "11\t000", "11\n000", " once",
    "אבג", "Latin", "123", "", "\u05b0", "\ufb1d", "\u200fאבג"].flatMap((last) => [["A", last], ["A", "B", last]]),
];
const cases: { items: string[]; type: number; style: number }[] = [];
for (const [type] of types.entries()) {
  for (const [style] of styles.entries()) {
    for (const items of lists) cases.push({ items, type, style });
  }
}
const rows: Record<string, string[]> = {};
for (const locale of [...locales, "en-AU", "zh-TW", "es-MX", "iw", "en-u-nu-arab"]) {
  const formatters = types.flatMap((type) => styles.map((style) => new Intl.ListFormat(locale, { type, style })));
  rows[locale] = cases.map((c) => formatters[c.type * 3 + c.style]!.format(c.items));
}
const golden = { icu: process.versions.icu, cldr: process.versions.cldr, cases, locales: rows };
await writeFile(join(dir, "list_icu.json.gz"), gzipSync(JSON.stringify(golden) + "\n", { level: 9 }));
console.log(`${Object.keys(rows).length} locales, ${cases.length} cases each`);
