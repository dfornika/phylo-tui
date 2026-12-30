package query

import "testing"

var cols = []string{"sample_id", "place", "sample_type", "depth", "collection_date"}

func TestMatch(t *testing.T) {
	rows := map[string][]string{
		"S1": {"S1", "Eastport", "rectal swab", "30", "2026-03-01"},
		"S2": {"S2", "Ashford", "blood", "8", "2026-04-15"},
		"S3": {"S3", "", "urine", "", ""},
		"S4": nil, // no metadata
	}
	for _, c := range []struct {
		q    string
		want string // leaves that match, in order
	}{
		{"east", "S1"},
		{"s", "S1S2S3S4"},
		{"!swab", "S2S3S4"},
		{"place=eastport", "S1"},
		{"PLACE=Eastport,ashford", "S1S2"},
		{"place!=Eastport", "S2S3S4"},
		{"sample_type~swab", "S1"},
		{`sample_type="rectal swab"`, "S1"},
		{"sample_type!~swab", "S2S3S4"},
		{"depth>10", "S1"},
		{"depth<=8", "S2"},
		{"depth>9 place=ashford", ""},
		{"coll>=2026-04-01", "S2"},
		{"col<2026-04", "S1"},
		{`place=""`, "S3S4"},
		{"name=s2", "S2"},
		{"sample_id~3", "S3"},
		{"pl=ashford", "S2"},
		{"type~blood", "S2"}, // "type" is no prefix, but a plain search would be "~"
	} {
		q, err := Parse(c.q, cols)
		if c.q == "type~blood" {
			if err == nil {
				t.Errorf("%q: no error for an unknown column", c.q)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.q, err)
			continue
		}
		got := ""
		for _, id := range []string{"S1", "S2", "S3", "S4"} {
			var row []string
			if rows[id] != nil {
				row = LowerRow(rows[id])
			}
			if q.Match(Lower(id), row) {
				got += id
			}
		}
		if got != c.want {
			t.Errorf("%q matches %q, want %q", c.q, got, c.want)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, s := range []string{"sample=x", "nope=1", `place="open`, "=x", "depth>"} {
		if _, err := Parse(s, cols); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
	if q, err := Parse("   ", cols); q != nil || err != nil {
		t.Error("blank query")
	}
	if _, err := Parse("place=x", nil); err == nil {
		t.Error("a column without metadata")
	}
	if q, _ := Parse("name~s", nil); !q.Match("s1", nil) {
		t.Error("name works without metadata")
	}
}
