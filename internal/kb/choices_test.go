package kb_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const colors = ":::choose-one\n- [x] Red\n- [ ] Blue\n:::\n"

func (e *env) write(pageID, markdown string) {
	e.t.Helper()
	e.must(kb.CmdUpdatePageContent, map[string]any{"pageId": pageID, "markdown": markdown,
		"baseContentRevision": e.readPage(pageID).ContentRevision})
}

func TestPageChoicesDone(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Colors")
	_, err := e.dispatch(kb.CmdSetChoicesDone, map[string]any{"pageId": p, "done": true})
	reason(t, err, pipeline.CodeValidation, "no_choice_list")

	e.write(p, colors)
	before := e.readPage(p)
	raw := e.must(kb.CmdSetChoicesDone, map[string]any{"pageId": p, "done": true})
	var res kb.PageChoices
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	after := e.readPage(p)
	if m := after.ChoicesDone; m == nil || !m.Current || m.Kind != "user" || m.By == "" || res.ChoicesDone == nil || res.ChoicesDone.By != m.By {
		t.Fatalf("mark = %+v, result %+v", m, res.ChoicesDone)
	}
	if after.Revision != before.Revision+1 || after.ContentRevision != before.ContentRevision || res.Revision != after.Revision {
		t.Fatalf("revisions %d/%d, then %d/%d", before.Revision, before.ContentRevision, after.Revision, after.ContentRevision)
	}

	e.write(p, "Pick one.\n\n"+colors)
	if m := e.markdown(p).ChoicesDone; m == nil || !m.Current {
		t.Fatalf("mark after another edit = %+v", m)
	}
	e.write(p, strings.Replace(colors, "[ ] Blue", "[ ] Navy", 1))
	if m := e.markdown(p).ChoicesDone; m == nil || m.Current {
		t.Fatalf("mark after an option changed = %+v", m)
	}
	e.must(kb.CmdSetChoicesDone, map[string]any{"pageId": p, "done": false})
	if m := e.readPage(p).ChoicesDone; m != nil {
		t.Fatalf("mark after it was taken away = %+v", m)
	}
}

// Someone else may have changed the choices since the page was read.
func TestPageChoicesNotSeen(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Colors")
	e.write(p, colors)
	seen := e.readPage(p).ContentRevision
	e.write(p, "- [ ] sweep\n\n"+colors)
	_, err := e.dispatch(kb.CmdSetChoicesDone, map[string]any{"pageId": p, "done": true, "seenRevision": seen})
	reason(t, err, pipeline.CodeConflict, "choices_changed")
	if m := e.readPage(p).ChoicesDone; m != nil {
		t.Fatalf("mark = %+v", m)
	}
	e.must(kb.CmdSetChoicesDone, map[string]any{"pageId": p, "done": true, "seenRevision": seen + 1})
	e.must(kb.CmdSetChoicesDone, map[string]any{"pageId": p, "done": false, "seenRevision": seen})
	if m := e.readPage(p).ChoicesDone; m != nil {
		t.Fatalf("mark after it was taken away = %+v", m)
	}
}

// A copy asks the same question again: nobody has answered it there.
func TestPageFromTemplateHasNoMark(t *testing.T) {
	e := newEnv(t)
	tpl := e.page(e.home, "Question")
	e.write(tpl, colors)
	e.setTemplate(tpl, true)
	e.must(kb.CmdSetChoicesDone, map[string]any{"pageId": tpl, "done": true})
	p := id()
	e.must(kb.CmdCreatePage, map[string]any{"pageId": p, "folderId": e.home, "templateId": tpl, "name": "Copy"})
	if got := e.markdown(p); got.Markdown != colors || got.ChoicesDone != nil {
		t.Errorf("copy = %q, mark %+v", got.Markdown, got.ChoicesDone)
	}
}

func TestPageRefusesTwoTickedChoices(t *testing.T) {
	e := newEnv(t)
	p := e.page(e.home, "Colors")
	e.write(p, "# Color\n")
	both := strings.Replace(colors, "[ ] Blue", "[x] Blue", 1)
	for name, payload := range map[string]map[string]any{
		kb.CmdUpdatePageContent: {"pageId": p, "markdown": both, "baseContentRevision": 2},
		kb.CmdUpdatePageSection: {"pageId": p, "section": "Color", "markdown": "# Color\n\n" + both, "baseContentRevision": 2},
		kb.CmdCreatePage:        {"pageId": id(), "folderId": e.home, "name": "New", "markdown": both},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.dispatch(name, payload)
			if pe := code(t, err, pipeline.CodeValidation); !strings.Contains(pe.Message, `"Red" and "Blue" are both ticked`) {
				t.Errorf("message = %q", pe.Message)
			}
		})
	}
}
