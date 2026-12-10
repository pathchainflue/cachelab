package live

import "testing"

func TestVertexGenerateURL(t *testing.T) {
	global := vertexGenerateURL("p1", "global", "gemini-4-hydrogen")
	wantGlobal := "https://aiplatform.googleapis.com/v1/projects/p1/locations/global/publishers/google/models/gemini-4-hydrogen:generateContent"
	if global != wantGlobal {
		t.Fatalf("global:\n got %s\nwant %s", global, wantGlobal)
	}
	empty := vertexGenerateURL("p1", "", "gemini-4-hydrogen")
	if empty != wantGlobal {
		t.Fatalf("empty loc should be global, got %s", empty)
	}
	regional := vertexGenerateURL("p1", "us-central1", "gemini-2.5-flash")
	wantRegional := "https://us-central1-aiplatform.googleapis.com/v1/projects/p1/locations/us-central1/publishers/google/models/gemini-2.5-flash:generateContent"
	if regional != wantRegional {
		t.Fatalf("regional:\n got %s\nwant %s", regional, wantRegional)
	}
}
