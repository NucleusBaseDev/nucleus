package doc

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPreparedCorpusMatchesNormalConversion(t *testing.T) {
	paths := append(cases(t, corpusDir, ".md"), cases(t, filepath.Join(corpusDir, "agent"), ".md")...)
	paths = append(paths, "")
	for _, path := range paths {
		md := "<details open>\n<summary>**sum**</summary>\n[ENG-7](nucleus://issue/ENG-7)\n</details>\n"
		if path != "" {
			md = readFile(t, path+".md")
		}
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			old, err := FromMarkdown(md, testResolver{})
			if err != nil {
				t.Fatal(err)
			}
			want, wantWarnings, wantErr := ConvertWithWarnings(old, md, testResolver{})
			ctx, release, err := PrepareMarkdown(context.Background(), md)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			for range 2 {
				got, warnings, gotErr := ConvertPreparedWithWarnings(ctx, old, md, testResolver{})
				if !reflect.DeepEqual(gotErr, wantErr) || !reflect.DeepEqual(warnings, wantWarnings) || !reflect.DeepEqual(got, want) {
					t.Fatalf("prepared conversion differs: got %v / %v, want %v / %v", warnings, gotErr, wantWarnings, wantErr)
				}
			}
		})
	}
}

func TestPreparedEditedContentPreservesIDsAndResolverBehavior(t *testing.T) {
	old, err := FromMarkdown("# Heading\n\noriginal body\n\nunchanged\n", testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	md := "# Heading\n\n**edited** [ENG-7](nucleus://issue/ENG-7) ![x](javascript:alert)\n\nunchanged\n"
	for _, resolver := range []Resolver{nil, testResolver{}} {
		want, wantWarnings, err := ConvertWithWarnings(old, md, resolver)
		if err != nil {
			t.Fatal(err)
		}
		ctx, release, err := PrepareMarkdown(context.Background(), md)
		if err != nil {
			t.Fatal(err)
		}
		got, warnings, err := ConvertPreparedWithWarnings(ctx, old, md, resolver)
		release()
		if err != nil {
			t.Fatal(err)
		}
		if stripped(t, got) != stripped(t, want) || !reflect.DeepEqual(warnings, wantWarnings) {
			t.Fatalf("edited conversion differs; warnings %v, want %v", warnings, wantWarnings)
		}
		if got.Content[0].Attrs["id"] != old.Content[0].Attrs["id"] || got.Content[len(got.Content)-1].Attrs["id"] != old.Content[len(old.Content)-1].Attrs["id"] {
			t.Fatal("unchanged blocks lost their IDs")
		}
	}
}

func TestPreparationLimitsAndCancellation(t *testing.T) {
	ctx1, release1, err := PrepareMarkdown(context.Background(), "first")
	if err != nil {
		t.Fatal(err)
	}
	defer release1()
	_, release2, err := PrepareMarkdown(context.Background(), "second")
	if err != nil {
		t.Fatal(err)
	}
	defer release2()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := PrepareMarkdown(ctx, "third"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	if _, _, err := ConvertPreparedWithWarnings(ctx1, nil, "first", nil); err != nil {
		t.Fatal(err)
	}
}

func TestPreparationParserPanicReleasesSlot(t *testing.T) {
	old := preparationParser
	preparationParser = func(string) *parsedMarkdown { panic("parser panic") }
	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected parser panic")
			}
		}()
		_, _, _ = PrepareMarkdown(context.Background(), "panic")
	}()
	preparationParser = old
	defer func() { preparationParser = old }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, release1, err := PrepareMarkdown(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	defer release1()
	deadline, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	_, release2, err := PrepareMarkdown(deadline, "second")
	if err != nil {
		t.Fatalf("panic leaked preparation capacity: %v", err)
	}
	release2()
}

func TestPreparedErrorsAreDeferredUntilConversion(t *testing.T) {
	input := strings.Repeat("x", MaxMarkdownBytes+1)
	ctx, release, err := PrepareMarkdown(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, _, err := ConvertPreparedWithWarnings(ctx, nil, input, nil); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Fatalf("error: %v", err)
	}
}

func TestBulkPreparationParserPanicReleasesSlot(t *testing.T) {
	old := preparationParser
	preparationParser = func(string) *parsedMarkdown { panic("parser panic") }
	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected parser panic")
			}
		}()
		_, _, _ = PrepareMarkdownBatch(context.Background(), []string{"panic"})
	}()
	preparationParser = old
	defer func() { preparationParser = old }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, release1, err := PrepareMarkdown(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	defer release1()
	_, release2, err := PrepareMarkdown(ctx, "second")
	if err != nil {
		t.Fatalf("panic leaked preparation slot: %v", err)
	}
	release2()
}
