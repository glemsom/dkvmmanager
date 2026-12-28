package models

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/glemsom/dkvmmanager/internal/config"
	"github.com/glemsom/dkvmmanager/internal/domain"
	"github.com/glemsom/dkvmmanager/internal/tui/models/form"
	"github.com/glemsom/dkvmmanager/internal/vm"
)

// TestCustomScriptFormInit tests form initialization with default config
func TestCustomScriptFormInit(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())

	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Default is custom mode (UseBuiltin = false) when no config saved
	if fm.config.UseBuiltin {
		t.Errorf("Default UseBuiltin should be false when not configured")
	}

	// Initial focus should be on toggle
	if fm.focusIndex != 0 {
		t.Errorf("Initial focusIndex = %d, want 0", fm.focusIndex)
	}

	// Should have toggle position
	if len(fm.positions) == 0 {
		t.Errorf("Expected positions to be populated")
	}
}

// TestCustomScriptFormToggleBuiltin tests toggling between builtin and custom mode
func TestCustomScriptFormToggleBuiltin(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Initial: custom mode (UseBuiltin = false by default), so path positions should show
	// In custom mode: toggle, start_path, start_browse, stop_path, stop_browse, save, cancel = 7 positions
	if len(fm.positions) != 7 {
		t.Errorf("Expected 7 positions in custom mode initially, got %d", len(fm.positions))
	}

	// Toggle to builtin mode via Enter key
	model, _ := fm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	fm = model.(*StartStopScriptFormModel)

	// After toggle: should be builtin mode
	if !fm.config.UseBuiltin {
		t.Errorf("UseBuiltin should be true after toggle")
	}

	// In builtin mode: toggle, save, cancel = 3 positions
	if len(fm.positions) != 3 {
		t.Errorf("Expected 3 positions in builtin mode, got %d", len(fm.positions))
	}

	// Toggle back to custom
	model, _ = fm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	fm = model.(*StartStopScriptFormModel)

	if fm.config.UseBuiltin {
		t.Errorf("UseBuiltin should be false after second toggle")
	}

	// Back to custom mode: 7 positions
	if len(fm.positions) != 7 {
		t.Errorf("Expected 7 positions in custom mode, got %d", len(fm.positions))
	}
}

// TestCustomScriptFormNavigation tests Tab navigation between fields
func TestCustomScriptFormNavigation(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Start at toggle (index 0)
	if fm.currentPos().Key != "toggle" {
		t.Fatalf("Expected initial key toggle, got %s", fm.currentPos().Key)
	}

	// In custom mode initially: 7 positions (0-6)
	// Tab moves to index 1
	model, _ := fm.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	fm = model.(*StartStopScriptFormModel)
	if fm.focusIndex != 1 {
		t.Errorf("Expected focusIndex 1 after Tab, got %d", fm.focusIndex)
	}

	// Up arrow at index 1 should go to index 0
	model, _ = fm.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	fm = model.(*StartStopScriptFormModel)
	if fm.focusIndex != 0 {
		t.Errorf("Expected focusIndex 0 after Up, got %d", fm.focusIndex)
	}

	// Down arrow should go to index 1
	model, _ = fm.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	fm = model.(*StartStopScriptFormModel)
	if fm.focusIndex != 1 {
		t.Errorf("Expected focusIndex 1 after Down, got %d", fm.focusIndex)
	}
}

// TestCustomScriptFormRenderBuiltin tests rendering in builtin mode
func TestCustomScriptFormRenderBuiltin(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Set size and render
	fm.SetSize(78, 20)
	viewContent := fm.View().Content

	// Should contain key text
	if !strings.Contains(viewContent, "Custom Start/Stop Script") {
		t.Error("Expected 'Custom Start/Stop Script' in view")
	}
	// Should show single-line toggle
	if !strings.Contains(viewContent, "[Builtin]") {
		t.Error("Expected '[Builtin]' in view")
	}
	if !strings.Contains(viewContent, "[Custom]") {
		t.Error("Expected '[Custom]' in view")
	}
	if !strings.Contains(viewContent, "Save") {
		t.Error("Expected 'Save' in view")
	}
	if !strings.Contains(viewContent, "Cancel") {
		t.Error("Expected 'Cancel' in view")
	}
}

// TestCustomScriptFormRenderCustom tests rendering in custom mode
func TestCustomScriptFormRenderCustom(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Switch to custom mode
	fm.config.UseBuiltin = false
	fm.rebuildPositions()
	fm.SetSize(78, 20)
	viewContent := fm.View().Content

	// Should show script paths
	if !strings.Contains(viewContent, "Start Script") {
		t.Error("Expected 'Start Script' in custom mode view")
	}
	if !strings.Contains(viewContent, "Stop Script") {
		t.Error("Expected 'Stop Script' in custom mode view")
	}
}

// TestCustomScriptFormRebuildPositions tests rebuildPositions updates positions correctly
func TestCustomScriptFormRebuildPositions(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Builtin mode: toggle, save, cancel
	fm.config.UseBuiltin = true
	fm.rebuildPositions()
	if len(fm.positions) != 3 {
		t.Errorf("Builtin mode: expected 3 positions, got %d", len(fm.positions))
	}

	// Custom mode: toggle, start_path, start_browse, stop_path, stop_browse, save, cancel
	fm.config.UseBuiltin = false
	fm.rebuildPositions()
	if len(fm.positions) != 7 {
		t.Errorf("Custom mode: expected 7 positions, got %d", len(fm.positions))
	}

	// Focus index clamped when out of bounds
	fm.focusIndex = 10
	fm.rebuildPositions()
	if fm.focusIndex != 0 {
		t.Errorf("Expected focusIndex clamped to 0, got %d", fm.focusIndex)
	}
}

// TestCustomScriptFormEffectiveCursor tests cursor position calculation
func TestCustomScriptFormEffectiveCursor(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Default (no offset): end of string
	val := fm.effectiveCursor("test", "hello")
	if val != 5 {
		t.Errorf("Expected cursor at end (5), got %d", val)
	}

	// Set offset
	fm.setCursorOffset("test", 2)
	val = fm.effectiveCursor("test", "hello")
	if val != 2 {
		t.Errorf("Expected cursor at 2, got %d", val)
	}

	// Offset beyond length clamped
	fm.setCursorOffset("test", 10)
	val = fm.effectiveCursor("test", "hello")
	if val != 5 {
		t.Errorf("Expected cursor clamped to 5, got %d", val)
	}

	// Negative offset returns end
	fm.setCursorOffset("test", -1)
	val = fm.effectiveCursor("test", "hello")
	if val != 5 {
		t.Errorf("Expected cursor at end for -1, got %d", val)
	}
}

// TestCustomScriptFormViewContent tests viewport content updates
func TestCustomScriptFormViewContent(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	fm.SetSize(78, 20)

	// View() now calls syncViewport, so renderedLines should be populated
	_ = fm.View()

	if len(fm.renderedLines) == 0 {
		t.Error("Expected rendered lines after SetSize and View()")
	}
}

// createTestVMManagerForScript creates a temporary VM manager for testing custom script form
func createTestVMManagerForScript(t *testing.T) *vm.Manager {
	t.Helper()

	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	os.MkdirAll(dataDir, 0755)

	cfg := &config.Config{
		DataFolder:    dataDir,
		VMsConfigFile: filepath.Join(dataDir, "vms.yaml"),
	}

	mgr, err := vm.NewManager(cfg)
	if err != nil {
		t.Fatalf("Failed to create test VM manager: %v", err)
	}

	// Pre-populate some PCI config for display in builtin mode
	pciCfg := domain.PCIPassthroughConfig{
		Devices: []domain.PCIPassthroughDevice{
			{Address: "0000:01:00.0", Name: "NVIDIA GPU"},
		},
	}
	if err := mgr.Repository().SaveConfig("pci_passthrough", pciCfg); err != nil {
		t.Logf("Warning: could not save PCI config: %v", err)
	}

	return mgr
}

// TestEnterOnStartBrowseCreatesFileBrowser tests that Enter on start script browse button opens file browser
func TestEnterOnStartBrowseCreatesFileBrowser(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// In custom mode: positions are [toggle, start_path, start_browse, stop_path, stop_browse, save, cancel]
	// Focus on start_browse (index 2)
	fm.focusIndex = 2

	// Verify focused on start_browse
	pos := fm.positions[fm.focusIndex]
	if pos.Kind != form.FocusButton || pos.Key != "start_browse" {
		t.Fatalf("Expected focus on start_browse, got Kind=%d Key=%s", pos.Kind, pos.Key)
	}

	// Press Enter - should create file browser
	model, cmd := fm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	fm = model.(*StartStopScriptFormModel)

	if fm.fileBrowser == nil {
		t.Fatal("Expected fileBrowser to be created after Enter on start_browse")
	}
	// FileBrowserModel.Init() returns a command to load the initial directory
	if cmd == nil {
		t.Error("Expected non-nil command from fileBrowser Init()")
	}
}

// TestEnterOnStopBrowseCreatesFileBrowser tests that Enter on stop script browse button opens file browser
func TestEnterOnStopBrowseCreatesFileBrowser(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// In custom mode: positions are [toggle, start_path, start_browse, stop_path, stop_browse, save, cancel]
	// Focus on stop_browse (index 4)
	fm.focusIndex = 4

	// Verify focused on stop_browse
	pos2 := fm.positions[fm.focusIndex]
	if pos2.Kind != form.FocusButton || pos2.Key != "stop_browse" {
		t.Fatalf("Expected focus on stop_browse, got Kind=%d Key=%s", pos2.Kind, pos2.Key)
	}

	// Press Enter - should create file browser
	model, cmd := fm.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	fm = model.(*StartStopScriptFormModel)

	if fm.fileBrowser == nil {
		t.Fatal("Expected fileBrowser to be created after Enter on stop_browse")
	}
	if cmd == nil {
		t.Error("Expected non-nil command from fileBrowser Init()")
	}
}

// TestFileSelectedStartPath tests that selecting a file sets the start script path
func TestFileSelectedStartPath(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Set up file browser was active for start script
	fm.fileBrowser = NewFileBrowserModel(FileTypeAll)
	fm.focusIndex = 2 // start_browse

	// Simulate file selection
	msg := FileSelectedMsg{Path: "/path/to/start-script.sh", Canceled: false}
	fm.handleFileSelected(msg)

	if fm.fileBrowser != nil {
		t.Error("Expected fileBrowser to be cleared after selection")
	}
	if fm.config.StartScript != "/path/to/start-script.sh" {
		t.Errorf("Expected StartScript='/path/to/start-script.sh', got '%s'", fm.config.StartScript)
	}
}

// TestFileSelectedStopPath tests that selecting a file sets the stop script path
func TestFileSelectedStopPath(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Set up file browser was active for stop script
	fm.fileBrowser = NewFileBrowserModel(FileTypeAll)
	fm.focusIndex = 4 // stop_browse

	// Simulate file selection
	msg := FileSelectedMsg{Path: "/path/to/stop-script.sh", Canceled: false}
	fm.handleFileSelected(msg)

	if fm.fileBrowser != nil {
		t.Error("Expected fileBrowser to be cleared after selection")
	}
	if fm.config.StopScript != "/path/to/stop-script.sh" {
		t.Errorf("Expected StopScript='/path/to/stop-script.sh', got '%s'", fm.config.StopScript)
	}
}

// TestFileSelectedCanceled tests that canceling file selection clears the browser
func TestFileSelectedCanceled(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Pre-set a path
	fm.config.StartScript = "/existing/script.sh"
	fm.fileBrowser = NewFileBrowserModel(FileTypeAll)
	fm.focusIndex = 2 // start_browse

	// Cancel selection
	msg := FileSelectedMsg{Path: "", Canceled: true}
	fm.handleFileSelected(msg)

	if fm.fileBrowser != nil {
		t.Error("Expected fileBrowser to be cleared after cancel")
	}
	// Path should be unchanged
	if fm.config.StartScript != "/existing/script.sh" {
		t.Errorf("Expected StartScript unchanged, got '%s'", fm.config.StartScript)
	}
}

// TestStartStopScriptKeyDelegationToFileBrowser tests that keys are delegated to active file browser
func TestStartStopScriptKeyDelegationToFileBrowser(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Activate file browser
	fm.fileBrowser = NewFileBrowserModel(FileTypeAll)

	// Send ESC key - should be delegated to file browser
	_, cmd := fm.Update(tea.KeyPressMsg{Code: tea.KeyEsc})

	if cmd == nil {
		t.Error("Expected file browser to return a command on ESC")
	}
	// Execute the command to get the FileSelectedMsg
	msg := cmd()
	fsm, ok := msg.(FileSelectedMsg)
	if !ok {
		t.Fatalf("Expected FileSelectedMsg, got %T", msg)
	}
	if !fsm.Canceled {
		t.Error("Expected ESC to produce canceled FileSelectedMsg")
	}
}

// TestCustomScriptFormSaveCancelFocus tests that Save and Cancel buttons
// show correct hint text highlighting when focused.
func TestCustomScriptFormSaveCancelFocus(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	// Use builtin mode: positions = [toggle, save, cancel]
	fm.config.UseBuiltin = true
	fm.rebuildPositions()
	fm.SetSize(78, 20)

	// Render reference styled strings
	saveStyled := startStopScriptSaveStyle.Render("[Space/Enter] Save")
	cancelStyled := startStopScriptSaveStyle.Render("[ESC] Cancel")
	saveMuted := startStopScriptMutedStyle.Render("[Space/Enter] Save")
	cancelMuted := startStopScriptMutedStyle.Render("[ESC] Cancel")

	// Focus on save (index 1)
	fm.focusIndex = 1
	saveView := fm.View().Content

	// Save-focused: Save part should be highlighted, Cancel part muted
	if !strings.Contains(saveView, saveStyled) {
		t.Error("Save-focused: '[Space/Enter] Save' should be highlighted (save style)")
	}
	if !strings.Contains(saveView, cancelMuted) {
		t.Error("Save-focused: '[ESC] Cancel' should be muted")
	}

	// Focus on cancel (index 2)
	fm.focusIndex = 2
	cancelView := fm.View().Content

	// Cancel-focused: Cancel part should be highlighted, Save part muted
	if !strings.Contains(cancelView, saveMuted) {
		t.Error("Cancel-focused: '[Space/Enter] Save' should be muted")
	}
	if !strings.Contains(cancelView, cancelStyled) {
		t.Error("Cancel-focused: '[ESC] Cancel' should be highlighted (save style)")
	}

	// Unfocused: everything muted (rendered as one combined muted string)
	fm.focusIndex = 0 // toggle
	toggleView := fm.View().Content
	bothMuted := startStopScriptMutedStyle.Render("[Space/Enter] Save    [ESC] Cancel")
	if !strings.Contains(toggleView, bothMuted) {
		t.Error("Toggle-focused: hint should appear fully muted")
	}
}

// TestStartStopScriptViewShowsFileBrowserWhenActive tests that the View shows file browser when active
func TestStartStopScriptViewShowsFileBrowserWhenActive(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	fm.SetSize(78, 20)

	// Without file browser, should show form
	viewContent := fm.View().Content
	if viewContent == "" {
		t.Error("Expected non-empty view")
	}
	if !strings.Contains(viewContent, "Custom Start/Stop Script") {
		t.Error("Expected form content when file browser not active")
	}

	// With active file browser, should show file browser view
	fm.fileBrowser = NewFileBrowserModel(FileTypeAll)
	viewContent = fm.View().Content
	if viewContent == "" {
		t.Error("Expected non-empty file browser view")
	}
	// File browser view shows directory contents
	if !strings.Contains(viewContent, "/") {
		t.Error("Expected file browser to show path")
	}
}

// TestStartStopScriptFormTypeIntoEmptyStartPath verifies typing into an empty
// start path field stores exactly the typed text (not the default placeholder).
func TestStartStopScriptFormTypeIntoEmptyStartPath(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	sf := form.NewScrollableForm(fm)
	sf.SetSize(80, 24)
	sf.SetFocusIndex(1) // start_path

	for _, ch := range "abc" {
		res, _ := sf.Update(tea.KeyPressMsg{Code: ch, Text: string(ch)})
		sf = res.(*form.ScrollableForm)
	}

	if fm.config.StartScript != "abc" {
		t.Errorf("Expected StartScript 'abc', got %q", fm.config.StartScript)
	}
}

// TestStartStopScriptFormTypeIntoEmptyStopPath verifies typing into an empty
// stop path field stores exactly the typed text (not the default placeholder).
func TestStartStopScriptFormTypeIntoEmptyStopPath(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	sf := form.NewScrollableForm(fm)
	sf.SetSize(80, 24)
	sf.SetFocusIndex(3) // stop_path

	for _, ch := range "xyz" {
		res, _ := sf.Update(tea.KeyPressMsg{Code: ch, Text: string(ch)})
		sf = res.(*form.ScrollableForm)
	}

	if fm.config.StopScript != "xyz" {
		t.Errorf("Expected StopScript 'xyz', got %q", fm.config.StopScript)
	}
}

// TestStartStopScriptFormBackspaceDeleteEmptyField verifies backspace and
// delete are no-ops on an empty field, and edit operations behave sanely.
func TestStartStopScriptFormBackspaceDeleteEmptyField(t *testing.T) {
	vmManager := createTestVMManagerForScript(t)
	fm, err := NewStartStopScriptFormModel(vmManager.Repository())
	if err != nil {
		t.Fatalf("Failed to create form: %v", err)
	}

	sf := form.NewScrollableForm(fm)
	sf.SetSize(80, 24)
	sf.SetFocusIndex(1) // start_path

	// Backspace/delete on empty field are no-ops
	res, _ := sf.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	sf = res.(*form.ScrollableForm)
	res, _ = sf.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	sf = res.(*form.ScrollableForm)
	if fm.config.StartScript != "" {
		t.Errorf("Expected empty StartScript preserved, got %q", fm.config.StartScript)
	}

	// Type, then backspace and delete behave sanely
	for _, ch := range "ab" {
		res, _ = sf.Update(tea.KeyPressMsg{Code: ch, Text: string(ch)})
		sf = res.(*form.ScrollableForm)
	}
	if fm.config.StartScript != "ab" {
		t.Fatalf("Expected StartScript 'ab', got %q", fm.config.StartScript)
	}

	// Backspace removes last char
	res, _ = sf.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	sf = res.(*form.ScrollableForm)
	if fm.config.StartScript != "a" {
		t.Errorf("Expected StartScript 'a' after backspace, got %q", fm.config.StartScript)
	}

	// Delete at end is a no-op
	res, _ = sf.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	sf = res.(*form.ScrollableForm)
	if fm.config.StartScript != "a" {
		t.Errorf("Expected StartScript 'a' after delete at end, got %q", fm.config.StartScript)
	}

	// Backspace clears field; further backspace/delete stay no-ops
	res, _ = sf.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	sf = res.(*form.ScrollableForm)
	res, _ = sf.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	sf = res.(*form.ScrollableForm)
	res, _ = sf.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	sf = res.(*form.ScrollableForm)
	if fm.config.StartScript != "" {
		t.Errorf("Expected empty StartScript, got %q", fm.config.StartScript)
	}
}

func TestStartStopScriptForm_ScrollableChar_DrawsCursor(t *testing.T) {
	mgr := createTestVMManagerForScript(t)
	sm, err := NewStartStopScriptModel(mgr.Repository())
	if err != nil {
		t.Fatalf("Failed to create model: %v", err)
	}

	model, _ := sm.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	sm = model.(*StartStopScriptModel)

	// focusIndex 0 = toggle; 1 = start_path
	for i := 0; i < 1; i++ {
		model, _ = sm.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		sm = model.(*StartStopScriptModel)
	}

	model, _ = sm.Update(tea.KeyPressMsg{Text: "a"})
	sm = model.(*StartStopScriptModel)

	if got := sm.View().Content; !strings.Contains(got, "▌") {
		t.Fatalf("expected cursor indicator in view, got:\n%s", got)
	}
}

func TestStartStopScriptForm_CursorOffset(t *testing.T) {
	mgr := createTestVMManagerForScript(t)
	sm, err := NewStartStopScriptModel(mgr.Repository())
	if err != nil {
		t.Fatalf("Failed to create model: %v", err)
	}
	fm := sm.Form()
	pos := form.FocusPos{Kind: form.FocusText, Label: "Start Script", Key: "start_path"}

	val := fm.getScriptPath(pos.Key)
	if got := fm.CursorOffset(pos); got != len(val) {
		t.Fatalf("expected offset %d, got %d", len(val), got)
	}

	fm.HandleChar(pos, "z")
	if got := fm.CursorOffset(pos); got != len(fm.getScriptPath(pos.Key)) {
		t.Fatalf("expected offset at end after char, got %d", got)
	}
}
