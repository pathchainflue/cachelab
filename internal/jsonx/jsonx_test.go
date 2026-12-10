package jsonx

import "testing"

func TestKeyOrderPreserved(t *testing.T) {
	src := []byte(`{"z":1,"a":2,"m":3}`)
	n, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	got := n.Keys()
	want := []string{"z", "a", "m"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("keys %v", got)
	}
	if n.Field("a").Num != "2" {
		t.Fatalf("a=%s", n.Field("a").Num)
	}
	if n.Offset != 0 {
		t.Fatalf("offset %d", n.Offset)
	}
}

func TestOffsets(t *testing.T) {
	src := []byte("{\n  \"hello\": \"world\"\n}")
	n, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	f := n.Fields[0]
	if f.Key != "hello" {
		t.Fatal(f.Key)
	}
	raw := string(f.Value.Raw(src))
	if raw != `"world"` {
		t.Fatalf("raw=%q", raw)
	}
}

func TestArrayAndTypes(t *testing.T) {
	src := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}],"n":1.5,"ok":true,"z":null}`)
	n, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	c := n.Field("contents")
	if c.Kind != KindArray || len(c.Elems) != 1 {
		t.Fatalf("contents %+v", c)
	}
	if n.Field("ok").Bool != true || n.Field("z").Kind != KindNull {
		t.Fatal("types")
	}
}

func TestRejectsTrailing(t *testing.T) {
	_, err := Parse([]byte(`{"a":1} 2`))
	if err == nil {
		t.Fatal("expected error")
	}
}
