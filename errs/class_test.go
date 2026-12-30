package errs

import (
	"errors"
	"testing"
)

func TestClassifyWalksWrapChain(t *testing.T) {
	cause := errors.New("bad save data")
	err := Wrap("save", "Load", WithClass(ClassData, cause))
	if got := Classify(err); got != ClassData {
		t.Errorf("Classify = %v, want ClassData", got)
	}
	if !errors.Is(err, cause) {
		t.Error("WithClass wrapper lost the cause for errors.Is")
	}
	if got := Classify(errors.New("plain")); got != ClassUnspecified {
		t.Errorf("Classify(plain) = %v, want ClassUnspecified", got)
	}
	if WithClass(ClassBug, nil) != nil {
		t.Error("WithClass(_, nil) must be nil")
	}
	if ClassBug.String() != "bug" || ClassData.String() != "data" || ClassUnspecified.String() != "unspecified" {
		t.Error("unexpected Class strings")
	}
}
