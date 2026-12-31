package doc

import (
	"errors"
	"strings"
	"testing"
)

const colorChoice = ":::choose-one\n- [x] Red\n- [ ] Blue\n:::\n"

// A tree from before the kinds existed keeps its bytes, and one that names the
// default is stored without it.
func TestToDoListStoresNoKind(t *testing.T) {
	for _, attrs := range []map[string]any{nil, {"choice": nil}, {"choice": ""}} {
		d := validDoc(t, block(TypeTaskList, attrs, block(TypeTaskItem, nil, para(txt("a")))))
		data, err := MarshalJSON(d)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "choice") {
			t.Errorf("attrs %v: stored %s", attrs, data)
		}
	}
}

func TestChoiceFenceRefusals(t *testing.T) {
	const notAList = "holds one checklist and nothing else"
	for name, c := range map[string]struct{ md, want string }{
		"never closed":        {":::choose-one\n- [ ] a\n\nThe rest.\n", ":::choose-one fence is not closed"},
		"closed too short":    {"::::choose-one\n- [ ] a\n:::\n", "end it with a line of 4 colons"},
		"closed in its list":  {":::choose-one\n- [ ] a\n  :::\n", "is not closed"},
		"empty":               {":::choose-any\n:::\n", notAList},
		"a paragraph":         {":::choose-any\nPick:\n\n- [ ] a\n:::\n", notAList},
		"a plain list":        {":::choose-any\n- a\n:::\n", notAList},
		"plain items as well": {":::choose-any\n- [ ] a\n- b\n:::\n", notAList},
		"two lists":           {":::choose-any\n- [ ] a\n\n* [ ] b\n:::\n", notAList},
		"another fence":       {"::::choose-any\n:::choose-one\n- [ ] a\n:::\n::::\n", notAList},
		"two ticked":          {":::choose-one\n- [x] a\n- [ ] b\n- [x] c\n:::\n", `"a" and "c" are both ticked`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := FromMarkdown(c.md, nil)
			var ve *ValidationError
			if !errors.As(err, &ve) || !strings.Contains(ve.Message, c.want) {
				t.Fatalf("FromMarkdown(%q) = %v, want a refusal with %q", c.md, err, c.want)
			}
		})
	}
}

func TestLongItemIsCutInARefusal(t *testing.T) {
	_, err := FromMarkdown(":::choose-one\n- [x] "+strings.Repeat("ü", 500)+"\n- [x] b\n:::\n", nil)
	if err == nil || len(err.Error()) > 400 {
		t.Fatalf("err = %v", err)
	}
}

func TestChangingTheKindKeepsIDs(t *testing.T) {
	old := fromMD(t, "- [x] Red\n- [ ] Blue\n")
	next, err := Replace(old, colorChoice, nil)
	if err != nil {
		t.Fatal(err)
	}
	var was, is []string
	blockIDs(old.Content, &was)
	blockIDs(next.Content, &is)
	if strings.Join(was, " ") != strings.Join(is, " ") {
		t.Errorf("ids changed: %v to %v", was, is)
	}
	if ToMarkdown(next) != colorChoice {
		t.Errorf("the list is now %q", ToMarkdown(next))
	}
}

func TestTickInChoiceLists(t *testing.T) {
	const page = ":::choose-one\n- [x] Red\n- [ ] Blue\n  - [x] navy\n:::\n\n:::choose-any\n- [x] Bell\n- [ ] Lights\n:::\n"
	for name, c := range map[string]struct {
		refs    []TaskRef
		checked bool
		want    string // "" for no change
	}{
		"takes the place of the choice": {[]TaskRef{{Text: "Blue"}}, true, strings.NewReplacer("[x] Red", "[ ] Red", "[ ] Blue", "[x] Blue").Replace(page)},
		"the same item twice":           {[]TaskRef{{N: 2}, {Text: "blue"}}, true, strings.NewReplacer("[x] Red", "[ ] Red", "[ ] Blue", "[x] Blue").Replace(page)},
		"already chosen":                {[]TaskRef{{Text: "Red"}}, true, ""},
		"clears the choice":             {[]TaskRef{{Text: "Red"}}, false, strings.Replace(page, "[x] Red", "[ ] Red", 1)},
		"any number of any":             {[]TaskRef{{Text: "Lights"}}, true, strings.Replace(page, "[ ] Lights", "[x] Lights", 1)},
		"a nested to-do is on its own":  {[]TaskRef{{Text: "navy"}}, false, strings.Replace(page, "[x] navy", "[ ] navy", 1)},
	} {
		t.Run(name, func(t *testing.T) {
			d := fromMD(t, page)
			changed, err := SetTaskItems(d, "", c.refs, c.checked)
			if err != nil {
				t.Fatal(err)
			}
			want := c.want
			if want == "" {
				want = page
			}
			if got := ToMarkdown(d); got != want || changed != (c.want != "") {
				t.Errorf("changed %v:\n%s", changed, got)
			}
		})
	}
}

func TestTwoTicksInOneListChangeNothing(t *testing.T) {
	d := fromMD(t, colorChoice)
	changed, err := SetTaskItems(d, "", []TaskRef{{Text: "Red"}, {Text: "Blue"}}, true)
	var ve *ValidationError
	if changed || !errors.As(err, &ve) || !strings.Contains(ve.Message, `"Red" or "Blue"`) {
		t.Errorf("changed %v, err %v", changed, err)
	}
	if ToMarkdown(d) != colorChoice {
		t.Errorf("the list is now %q", ToMarkdown(d))
	}
}

func TestChoicesDigest(t *testing.T) {
	of := func(md string) string { return ChoicesDigest(fromMD(t, md)) }
	if d := of("- [x] Red\n"); d != "" {
		t.Errorf("a list of things to do has the digest %q", d)
	}
	base := of(colorChoice)
	for name, md := range map[string]string{
		"other content":    "# Color\n\n" + colorChoice + "\n- [x] a to-do\n",
		"formatting":       ":::choose-one\n- [x] **Red**\n- [ ] Blue\n:::\n",
		"a nested to-do":   ":::choose-one\n- [x] Red\n  - [ ] mix it\n- [ ] Blue\n:::\n",
		"in another place": "> :::choose-one\n> - [x] Red\n> - [ ] Blue\n> :::\n",
	} {
		if of(md) != base {
			t.Errorf("%s changes the digest", name)
		}
	}
	for name, md := range map[string]string{
		"a tick":       ":::choose-one\n- [ ] Red\n- [x] Blue\n:::\n",
		"no tick":      ":::choose-one\n- [ ] Red\n- [ ] Blue\n:::\n",
		"the kind":     ":::choose-any\n- [x] Red\n- [ ] Blue\n:::\n",
		"an option":    ":::choose-one\n- [x] Red\n- [ ] Navy\n:::\n",
		"a new option": ":::choose-one\n- [x] Red\n- [ ] Blue\n- [ ] Green\n:::\n",
		"a new list":   colorChoice + "\n:::choose-any\n- [ ] Bell\n:::\n",
	} {
		if of(md) == base {
			t.Errorf("%s doesn't change the digest", name)
		}
	}
}

func TestSearchTextLeavesFencesOut(t *testing.T) {
	for _, b := range BlockTexts(fromMD(t, colorChoice)) {
		if strings.Contains(b.Text, ":::") || strings.Contains(b.Text, "choose") {
			t.Errorf("search text holds the fence: %q", b.Text)
		}
	}
}
