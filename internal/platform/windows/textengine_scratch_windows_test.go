package windows

import "testing"

func TestTextTableScratchReusesNormalLinesAndDropsOversizedBuffers(t *testing.T) {
	engine := &textEngine{}
	first := engine.scratchInt32(&engine.byteScratch, 4096)
	if len(first) != 4096 || cap(first) < 4096 {
		t.Fatalf("first scratch = len %d cap %d", len(first), cap(first))
	}
	firstPtr := &first[0]
	second := engine.scratchInt32(&engine.byteScratch, 2048)
	if &second[0] != firstPtr {
		t.Fatal("normal caret tables did not reuse the scratch buffer")
	}
	if got := engine.scratchInt32(&engine.byteScratch, retainedTextTableScratch+1); len(got) != retainedTextTableScratch+1 {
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
