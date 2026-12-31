import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { figure, figures, homepageFigures } from './figures.ts';
import { home } from './home.ts';

const docs = new URL('../../../docs/', import.meta.url);
const read = (path: string) => readFileSync(new URL(path, docs), 'utf8');

test('every tracked measurement is still stated by the report it quotes', () => {
  for (const figure of figures) {
    assert.ok(read(figure.document).includes(figure.evidence), `${figure.document} no longer contains "${figure.evidence}"`);
  }
});

test('a figure that the report calls a miss is shown as one, and nothing else is', () => {
  const m0 = read('benchmarks/m0-darwin-arm64.md');
  for (const figure of figures) {
    const row = m0.split('\n').find(line => line.includes(figure.evidence));
    if (row?.includes('| Miss |')) assert.ok(figure.miss, `${figure.id} is a miss in its report`);
    if (row?.includes('| Pass |')) assert.ok(!figure.miss, `${figure.id} passes in its report`);
  }
});

test('each headline measurement agrees with its report and has localized copy', () => {
  const ids = homepageFigures.map(entry => entry.id);
  assert.equal(new Set(ids).size, ids.length);
  for (const { id, value } of homepageFigures) {
    const report = figure(id);
    assert.ok(!report.miss, `${id} is a miss and belongs in the performance guide`);
    const decimals = value.split('.')[1]?.length ?? 0;
    assert.equal(Number.parseFloat(report.evidence).toFixed(decimals), value);
  }
  for (const locale of ['zh', 'en'] as const) {
    assert.deepEqual(Object.keys(home[locale].measures).sort(), [...ids].sort());
    assert.ok(Object.values(home[locale].measures).every(measure => measure.label.trim()));
  }
});

test('the performance guide quotes the same numbers in both languages', () => {
  for (const locale of ['zh', 'en']) {
    const guide = readFileSync(new URL(`../../content/guides/${locale}/performance.md`, import.meta.url), 'utf8');
    for (const id of ['binary', 'footprint', 'firstFrame', 'unchanged', 'update']) {
      const figure = figures.find(entry => entry.id === id)!;
      const quoted = figure.evidence.replace(' after initial present', '').replace(/ ns\/op$/, ' ns');
      assert.ok(guide.includes(quoted), `${locale}/performance.md is missing ${quoted}`);
    }
  }
});
