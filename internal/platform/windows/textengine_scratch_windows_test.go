package windows

import (
	"slices"
	"testing"
)

func TestTextTableScratchReusesNormalLinesAndDropsOversizedBuffers(t *testing.T) {
	engine := &textEngine{}
	first := engine.scratchInt32(&engine.byteScratch, engine.byteInline[:], 4096)
	if len(first) != 4096 || cap(first) < 4096 {
		t.Fatalf("first scratch = len %d cap %d", len(first), cap(first))
	}
	firstPtr := &first[0]
	second := engine.scratchInt32(&engine.byteScratch, engine.byteInline[:], 2048)
	if &second[0] != firstPtr {
		t.Fatal("normal caret tables did not reuse the scratch buffer")
	}
	if got := engine.scratchInt32(&engine.byteScratch, engine.byteInline[:], retainedTextTableScratch+1); len(got) != retainedTextTableScratch+1 {
		t.Fatalf("oversized scratch len = %d", len(got))
	}
	if cap(engine.byteScratch) > retainedTextTableScratch {
		t.Fatalf("oversized scratch was retained at cap %d", cap(engine.byteScratch))
	}

	clusters := engine.scratchClusterMetrics(4096)
	if len(clusters) != 4096 || cap(clusters) < 4096 {
		t.Fatalf("cluster scratch = len %d cap %d", len(clusters), cap(clusters))
	}
	if got := engine.scratchClusterMetrics(retainedTextTableScratch + 1); len(got) != retainedTextTableScratch+1 {
		t.Fatalf("oversized cluster scratch len = %d", len(got))
	}
	if cap(engine.clusterScratch) > retainedTextTableScratch {
		t.Fatalf("oversized cluster scratch was retained at cap %d", cap(engine.clusterScratch))
	}
}

func TestTextTableScratchUsesInlineStorageForShortRows(t *testing.T) {
	var engine textEngine
	got := engine.scratchInt32(&engine.byteScratch, engine.byteInline[:], len(engine.byteInline))
	if &got[0] != &engine.byteInline[0] {
		t.Fatal("short caret table did not use inline storage")
	}
	clusters := engine.scratchClusterMetrics(len(engine.clusterInline))
	if &clusters[0] != &engine.clusterInline[0] {
		t.Fatal("short cluster table did not use inline storage")
	}
}

func TestTextTableScratchClearsSurrogateInterior(t *testing.T) {
	var engine textEngine
	engine.caretOffsets("abcd")
	byteAt, unitAt := engine.caretOffsets("a😀z")
	if want := []int32{0, 1, 0, 5, 6}; !slices.Equal(byteAt, want) {
		t.Fatalf("UTF-16 to byte map = %v, want %v", byteAt, want)
	}
	if unitAt[0] != 0 || unitAt[1] != 1 || unitAt[5] != 3 || unitAt[6] != 4 {
		t.Fatalf("byte to UTF-16 map at rune boundaries = %v", unitAt)
	}
}
