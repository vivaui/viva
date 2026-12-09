package base

// DeclareEveryPaint turns off the reuse of a page's declaration while only the
// pointer moves (reuse.go), and ReusedPaints counts the paints that reused one,
// for the tests that compare the two.
func DeclareEveryPaint(on bool) { declareEveryPaint = on }

func ReusedPaints(p *Page) int { return p.kept.reused }

// PaintRoutes is how many entries the paint itself added to the page's routes:
// its focus groups and tables.
func PaintRoutes(p *Page) int { return len(p.groups) + len(p.groupIDs) + len(p.tables) }
