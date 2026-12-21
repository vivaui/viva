package app

import (
	"errors"
	"testing"
)

func TestSaveFileOverwriteConfirmation(t *testing.T) {
	driver, err := NewDriver(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	options := SaveFileOptions{SuggestedName: "report.txt", ApplicationHandlesOverwrite: true}
	if !windowsSaveFileOptions(options).ApplicationHandlesOverwrite {
		t.Error("synchronous save lost the caller's overwrite choice")
	}
	if err := driver.QueueSaveFile("", ErrCanceled); err != nil {
		t.Fatal(err)
	}
	// The native async picker opens the file before handing it to the app.
	if err := SaveFileAsync(options, func(sink *FileSink, err error) {
		if sink != nil || !errors.Is(err, ErrCanceled) {
			t.Fatalf("canceled save: sink=%v err=%v", sink, err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if got, ok := driver.LastSaveFileRequest(); !ok || got.ApplicationHandlesOverwrite || got.SuggestedName != options.SuggestedName {
		t.Fatalf("async save request = %+v, %v", got, ok)
	}
}
