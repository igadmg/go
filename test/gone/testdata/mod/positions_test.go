package demo

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Generated code is positioned at the GONE declaration it comes from, line
// for line, so a stack trace shows the declaration. The generated lines
// used to count on from it: the iterator of DemoQuery (line 26) ran at
// lines 27 and 29, and code of larger declarations ran past the end of
// demo.gone.
func TestGeneratedFramesAtDeclaration(t *testing.T) {
	const queryLine = 26 // type DemoQuery query { in demo.gone
	s := NewDemoEntityStorage()
	s.Make()
	var frames []runtime.Frame
	for range EachDemoQuery(s, nil) {
		pc := make([]uintptr, 16)
		n := runtime.Callers(1, pc)
		fs := runtime.CallersFrames(pc[:n])
		for {
			f, more := fs.Next()
			frames = append(frames, f)
			if !more {
				break
			}
		}
		break
	}
	found := false
	for _, f := range frames {
		if !strings.Contains(f.Function, "EachDemoQuery") {
			continue
		}
		found = true
		if filepath.Base(f.File) != "demo.gone" || f.Line != queryLine {
			t.Errorf("frame %s at %s:%d, want demo.gone:%d", f.Function, filepath.Base(f.File), f.Line, queryLine)
		}
	}
	if !found {
		t.Fatalf("no EachDemoQuery frame in %v", frames)
	}
}
