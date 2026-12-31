// Figures cited on the home page and performance guide. Each comes from a checked-in report on a
// named machine, and figures.test.ts fails if the quoted text is no longer in that
// report, so the page cannot keep claiming a number the repository stopped saying.
export interface Figure {
  id: string;
  // Path under the repository's docs/ directory.
  document: string;
  // Text that must appear verbatim in that document.
  evidence: string;
  // Whether the report itself calls this a miss against its budget.
  miss: boolean;
}

export const figures: Figure[] = [
  { id: 'binary', document: 'benchmarks/2026-12-12-release-sizes-darwin-arm64.md', evidence: '5,992,546 bytes', miss: true },
  { id: 'idle', document: 'benchmarks/m0-darwin-arm64.md', evidence: '0 after initial present', miss: false },
  { id: 'unchanged', document: 'benchmarks/m1-retained-scene-darwin-arm64.md', evidence: '2.012 ns/op', miss: false },
  { id: 'update', document: 'benchmarks/m1-retained-scene-darwin-arm64.md', evidence: '12.39 ns/op', miss: false },
  { id: 'showcase', document: 'benchmarks/2026-12-12-release-sizes-darwin-arm64.md', evidence: '10,076,706 bytes', miss: true },
  { id: 'footprint', document: 'benchmarks/m0-darwin-arm64.md', evidence: '26.3–26.8 MiB', miss: false },
  { id: 'firstFrame', document: 'benchmarks/m0-darwin-arm64.md', evidence: '123.075–373.643 ms', miss: false },
];

// Keep the headline values beside the reports they summarize. The tests check
// the rounding against each report and exclude misses from the home page.
export const homepageFigures = [
  { id: 'idle', value: '0' },
  { id: 'unchanged', value: '2.0' },
  { id: 'update', value: '12.4' },
] as const;

export const figureIDs = figures.map(figure => figure.id);
export function figure(id: string): Figure {
  const found = figures.find(entry => entry.id === id);
  if (!found) throw new Error(`Unknown figure: ${id}`);
  return found;
}
