package models

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/glemsom/dkvmmanager/internal/tui/models/form"
)

// TestVMCreateModelFileBrowserNavigationIsAsync verifies that directory
// navigation returns the load command instead of executing it synchronously
// inside Update.
func TestVMCreateModelFileBrowserNavigationIsAsync(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "root.iso"), nil, 0644); err != nil {
		t.Fatalf("write root.iso: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "inside.iso"), nil, 0644); err != nil {
		t.Fatalf("write inside.iso: %v", err)
	}

	fm := setupTestForm(t)
	create := &VMCreateModel{form: form.NewScrollableForm(fm)}

	fb := NewFileBrowserModel(FileTypeISO)
	fb.active = true
	fb.currentDir = root
	entries, err := fb.listDirectory(root)
	if err != nil {
		t.Fatalf("listDirectory: %v", err)
	}
	fb.files = entries
	fb.selectedIndex = 0
	for i, e := range fb.files {
		if e.IsDir && e.Path == sub {
			fb.selectedIndex = i
			break
		}
	}
	fm.fileBrowser = fb

	model, cmd := create.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected navigation to return a command")
	}

	updated := model.(*VMCreateModel)
	fm = updated.form.Model().(*VMFormModel)
	// The command must not have run yet: files should still be from root.
	if len(fm.fileBrowser.files) != len(entries) {
		t.Fatalf("expected files unchanged before command runs, got %d entries", len(fm.fileBrowser.files))
	}

	msg := cmd()
	if _, ok := msg.(DirectoryLoadedMsg); !ok {
		t.Fatalf("expected DirectoryLoadedMsg, got %T", msg)
	}
	model, _ = updated.Update(msg)
	fm = model.(*VMCreateModel).form.Model().(*VMFormModel)

	found := false
	for _, e := range fm.fileBrowser.files {
		if e.Name == "inside.iso" {
			found = true
		}
		if e.Name == "root.iso" {
			t.Fatal("expected root.iso not to be present after navigating into sub")
		}
	}
	if !found {
		t.Fatal("expected inside.iso after executing navigation command")
	}
}

// TestVMCreateModelAddDiskSelectionIsAsync verifies the file selection flow
// through AddDiskModel is processed asynchronously via returned commands.
func TestVMCreateModelAddDiskSelectionIsAsync(t *testing.T) {
	root := t.TempDir()
	diskPath := filepath.Join(root, "disk.qcow2")
	if err := os.WriteFile(diskPath, nil, 0644); err != nil {
		t.Fatalf("write disk: %v", err)
	}

	fm := setupTestForm(t)
	fm.hardDisks = []string{""}
	fm.browsingFieldName = "hardDisks"
	fm.browsingIndex = 0
	fm.rebuildPositions()

	ad := NewAddDiskModel(fm.vmManager)
	ad.active = true
	ad.step = 1
	fb := NewFileBrowserModel(FileTypeDiskImage)
	fb.active = true
	fb.currentDir = root
	entries, err := fb.listDirectory(root)
	if err != nil {
		t.Fatalf("listDirectory: %v", err)
	}
	fb.files = entries
	for i, e := range fb.files {
		if e.Path == diskPath {
			fb.selectedIndex = i
		}
	}
	ad.fileBrowser = fb
	fm.addDiskModel = ad

	create := &VMCreateModel{form: form.NewScrollableForm(fm)}

	model, cmd := create.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected file selection to return a command")
	}
	// Nothing should have been processed synchronously.
	if fm.hardDisks[0] != "" {
		t.Fatalf("expected disk path not set synchronously, got %q", fm.hardDisks[0])
	}
	if !fm.addDiskModel.active {
		t.Fatal("expected AddDiskModel to remain active until FileSelectedMsg is delivered")
	}

	model, cmd = model.Update(cmd())
	if cmd == nil {
		t.Fatal("expected DiskAddedMsg command after FileSelectedMsg")
	}
	msg := cmd()
	if _, ok := msg.(DiskAddedMsg); !ok {
		t.Fatalf("expected DiskAddedMsg, got %T", msg)
	}
	model, _ = model.Update(msg)
	fm = model.(*VMCreateModel).form.Model().(*VMFormModel)

	if fm.hardDisks[0] != diskPath {
		t.Errorf("expected hardDisks[0]=%q, got %q", diskPath, fm.hardDisks[0])
	}
	if fm.addDiskModel != nil {
		t.Error("expected addDiskModel cleared after selection")
	}
}

// TestVMEditModelFileBrowserNavigationIsAsync verifies the same asynchronous
// navigation behavior in the edit form.
func TestVMEditModelFileBrowserNavigationIsAsync(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "inside.iso"), nil, 0644); err != nil {
		t.Fatalf("write inside.iso: %v", err)
	}

	fm := setupTestForm(t)
	edit := &VMEditModel{form: form.NewScrollableForm(fm)}

	fb := NewFileBrowserModel(FileTypeISO)
	fb.active = true
	fb.currentDir = root
	entries, err := fb.listDirectory(root)
	if err != nil {
		t.Fatalf("listDirectory: %v", err)
	}
	fb.files = entries
	for i, e := range fb.files {
		if e.IsDir && e.Path == sub {
			fb.selectedIndex = i
		}
	}
	fm.fileBrowser = fb

	model, cmd := edit.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected navigation to return a command")
	}
	if len(fm.fileBrowser.files) != len(entries) {
		t.Fatal("expected files unchanged before command runs")
	}
	model, _ = model.Update(cmd())
	fm = model.(*VMEditModel).form.Model().(*VMFormModel)
	found := false
	for _, e := range fm.fileBrowser.files {
		if e.Name == "inside.iso" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected inside.iso after executing navigation command")
	}
}
