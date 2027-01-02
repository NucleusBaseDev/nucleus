package doc

import "testing"

func TestOnlyTicksDiffer(t *testing.T) {
	const text = "Intro\n\n- [ ] Before\n\n## Acceptance criteria\n\n- [x] One\n- [ ] Two\n  - [ ] Under it\n\nLast words\n"
	edit := func(change func(d *Doc)) string {
		d, err := FromMarkdown(text, nil)
		if err != nil {
			t.Fatal(err)
		}
		// The ids are the same in both trees, as after an edit.
		k := 0
		walkBlocks(d.Content, func(n *Node) {
			k++
			n.Attrs["id"] = string(rune('a' + k))
		})
		change(d)
		b, err := MarshalJSON(d)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	item := func(d *Doc, k int) *Node { return taskItems(d.Content)[k] }
	words := func(n *Node) *Node { return n.Content[0] }
	stored := edit(func(*Doc) {})
	for name, c := range map[string]struct {
		change func(d *Doc)
		want   bool
	}{
		"nothing":               {func(*Doc) {}, true},
		"a tick":                {func(d *Doc) { item(d, 2).Attrs["checked"] = true }, true},
		"a tick moved":          {func(d *Doc) { item(d, 1).Attrs["checked"] = false; item(d, 3).Attrs["checked"] = true }, true},
		"no state for unticked": {func(d *Doc) { delete(item(d, 2).Attrs, "checked") }, true},
		"a tick elsewhere":      {func(d *Doc) { item(d, 0).Attrs["checked"] = true }, false},
		"a criterion's text":    {func(d *Doc) { item(d, 2).Attrs["checked"] = true; words(words(item(d, 2))).Text = "Three" }, false},
		"text outside":          {func(d *Doc) { item(d, 2).Attrs["checked"] = true; words(d.Content[0]).Text = "Start" }, false},
		"a block less":          {func(d *Doc) { d.Content = d.Content[:len(d.Content)-1] }, false},
		"another heading":       {func(d *Doc) { item(d, 2).Attrs["checked"] = true; words(d.Content[2]).Text = "Done when" }, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := OnlyTicksDiffer([]byte(stored), []byte(edit(c.change)), "Acceptance criteria")
			if err != nil || got != c.want {
				t.Fatalf("only ticks differ = %v, %v; want %v", got, err, c.want)
			}
		})
	}
	if got, err := OnlyTicksDiffer([]byte(stored), []byte("{"), "Acceptance criteria"); got || err == nil {
		t.Fatalf("a broken tree: %v, %v", got, err)
	}
}
