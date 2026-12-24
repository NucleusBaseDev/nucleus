// Package sample has one of every shape a response struct can take, for the
// generator's tests.
package sample

import (
	"encoding/json"
	"time"
)

// Color is a closed list.
type Color string

const (
	Red  Color = "red"
	Blue Color = "blue"
)

const (
	SizeSmall = "small"
	SizeLarge = "large"
	MaxSize   = 3
)

// Moods is a closed list of plain strings.
var Moods = []string{"calm", "it's fine"}

// Computed isn't declared with its values.
var Computed = append([]string{}, Moods...)

// Counts holds no strings.
var Counts = []int{1}

type Count int

// Base is embedded.
type Base struct {
	ID string `json:"id"`
	// Hidden by the outer field.
	Name int `json:"name"`
}

// Inner is a struct of its own.
type Inner struct {
	OK bool `json:"ok"`
}

// All has every supported field.
//
// Two paragraphs, and a */ in the comment.
type All struct {
	Name string `json:"name"` // after the field
	Base
	Color    Color           `json:"color"`
	Mood     string          `json:"mood"`
	Moods    []string        `json:"moods"`
	Count    Count           `json:"count"`
	Ratio    float64         `json:"ratio"`
	Big      int64           `json:"big,string"`
	BigPtr   *int64          `json:"bigPtr,string"`
	Raw      json.RawMessage `json:"raw"`
	Any      any             `json:"any"`
	At       time.Time       `json:"at"`
	AtEmpty  time.Time       `json:"atEmpty,omitempty"`
	AtZero   time.Time       `json:"atZero,omitzero"`
	AtPtr    *time.Time      `json:"atPtr"`
	AtOpt    *time.Time      `json:"atOpt,omitempty"`
	List     []Inner         `json:"list"`
	ListOpt  []Inner         `json:"listOpt,omitempty"`
	ListSet  []Inner         `json:"listSet"`
	Ptrs     []*Inner        `json:"ptrs"`
	Fixed    [2]int          `json:"fixed"`
	Bytes    []byte          `json:"bytes"`
	Dict     map[string]int  `json:"dict"`
	ByNumber map[int]Inner   `json:"byNumber,omitempty"`
	Struct   Inner           `json:"struct"`
	Empty    Inner           `json:"empty,omitempty"`
	Zero     Inner           `json:"zero,omitzero"`
	Ptr      *Inner          `json:"ptr"`
	PtrOpt   *Inner          `json:"ptrOpt,omitempty"`
	Dashed   bool            `json:"with-dash"`
	Untagged string
	Skipped  string `json:"-"`
	private  string
}

// Use keeps the unexported field used.
func (a All) Use() string { return a.private }

// Stamp writes its own JSON.
type Stamp struct{ N int }

func (Stamp) MarshalJSON() ([]byte, error) { return []byte(`"stamp"`), nil }

type (
	Stamped      struct{ At Stamp }
	StampedEmbed struct{ Stamp }
	Unlisted     struct{ In Inner }
	Colored      struct{ C Color }
	Anonymous    struct{ In struct{ A int } }
	Channel      struct{ C chan int }
	Complex      struct{ C complex128 }
	Keys         struct{ M map[bool]int }
	PtrEmbed     struct{ *Inner }
	One          struct{ A int }
	Other        struct{ A int }
	Twice        struct {
		One
		Other
	}
	Later struct {
		Deep
		A string
	}
	Deep struct {
		A int
		B int
	}
)
