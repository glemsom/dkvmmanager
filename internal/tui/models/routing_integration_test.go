package models

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/glemsom/dkvmmanager/internal/config"
	"github.com/glemsom/dkvmmanager/internal/domain"
	"github.com/glemsom/dkvmmanager/internal/tui/models/form"
	"github.com/glemsom/dkvmmanager/internal/vm"
)

// TestMainModelUpdateRoutesAllFormSavedMsgs verifies that every FormSavedMsg
// closes the active form and returns to the configuration menu with a status.
func TestMainModelUpdateRoutesAllFormSavedMsgs(t *testing.T) {
	cases := []struct {
		name string
		msg  tea.Msg
	}{
		{"CPUOptions", CPUOptionsUpdatedMsg{}},
		{"CPUTopology", CPUTopologyUpdatedMsg{}},
		{"VCPUPinning", VCPUPinningUpdatedMsg{}},
		{"PCIPassthrough", PCIPassthroughUpdatedMsg{}},
		{"USBPassthrough", USBPassthroughUpdatedMsg{}},
		{"SSHPassword", SSHPasswordUpdatedMsg{}},
		{"StartStopScript", StartStopScriptSavedMsg{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := setupTestModel(t)
			reg := m.viewRegistry
			sub := NewSSHPasswordModel(true)
			reg.SetActiveModel(reg.GetDef(ViewSSHPassword), sub)
			m.currentView = ViewSSHPassword
			m.breadcrumbs.AddItem("Test", "test", 1)

			model, _ := m.Update(tc.msg)
			m = model.(*MainModel)

			wantStatus := form.FormSavedStatus(tc.msg)
			if wantStatus == "" {
				t.Fatalf("%T does not produce a status via FormSavedStatus", tc.msg)
			}
			if m.currentView != ViewConfigMenu {
				t.Errorf("expected ViewConfigMenu after %T, got %s", tc.msg, m.currentView)
			}
			if m.viewRegistry.IsActive() {
				t.Errorf("expected registry deactivated after %T", tc.msg)
			}
			if m.breadcrumbs.Len() != 0 {
				t.Errorf("expected breadcrumbs cleared after %T", tc.msg)
			}
			if got := m.statusBar.GetMessage(); got != wantStatus {
				t.Errorf("expected status %q, got %q", wantStatus, got)
			}
		})
	}
}

// TestMainModel_SavedFormReturnsToConfigMenu_EndToEnd drives the real SSH
// password form save flow from keypress through async result.
func TestMainModel_SavedFormReturnsToConfigMenu_EndToEnd(t *testing.T) {
	m := setupTestModel(t)
	m.dryRunMode = true
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	sub, err := m.viewRegistry.Activate(ViewSSHPassword, m)
	if err != nil {
		t.Fatalf("activate SSH password view: %v", err)
	}
	sub.SetSize(96, 24)
	m.currentView = ViewSSHPassword
	m.breadcrumbs.AddItem("Set SSH Password", ViewSSHPassword, 1)

	fm := sub.(*SSHPasswordModel).Form()
	fm.newPassword = "testpass123"
	fm.confirmPassword = "testpass123"
	sub.(*SSHPasswordModel).form.SetFocusIndex(2) // Apply button

	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = model.(*MainModel)
	if cmd == nil {
		t.Fatal("expected apply command from SSH form")
	}
	msg := cmd()
	if _, ok := msg.(SSHPasswordUpdatedMsg); !ok {
		t.Fatalf("expected SSHPasswordUpdatedMsg, got %T", msg)
	}

	model, _ = m.Update(msg)
	m = model.(*MainModel)
	if m.currentView != ViewConfigMenu {
		t.Errorf("expected ViewConfigMenu after save, got %s", m.currentView)
	}
	if m.viewRegistry.IsActive() {
		t.Error("expected form view deactivated after save")
	}
	if got := m.statusBar.GetMessage(); got != "SSH Password saved successfully" {
		t.Errorf("unexpected status message %q", got)
	}
}

// TestVMStartRace_InitThenVMStartedMessage verifies the asynchronous VM start
// contract: Init shows [STARTING] and arms the single status poll chain;
// VMStartedMsg arms log seeding/subscription, exit watcher and metrics once.
func TestVMStartRace_InitThenVMStartedMessage(t *testing.T) {
	vmObj := &domain.VM{Name: "race-vm", ID: "race-1"}
	m := NewVMRunningModel(vmObj, nil)
	m.SetSize(100, 30)

	// Init must dispatch status query even though runner is still nil.
	initCmd := m.Init()
	if initCmd == nil {
		t.Fatal("Init must return a command")
	}
	initMsg := initCmd()
	statusMsg, ok := initMsg.(VMStatusUpdateMsg)
	if !ok {
		t.Fatalf("expected initial VMStatusUpdateMsg from Init, got %T", initMsg)
	}
	if statusMsg.Status != "starting" {
		t.Errorf("expected initial status 'starting', got %q", statusMsg.Status)
	}

	updated, pollCmd := m.Update(statusMsg)
	m = updated.(*VMRunningModel)
	if pollCmd == nil {
		t.Fatal("expected status poll chain to arm after initial status")
	}
	if m.status != "starting" {
		t.Errorf("expected model status starting, got %q", m.status)
	}
	if !strings.Contains(m.View().Content, "[STARTING]") {
		t.Error("expected view to render [STARTING] while runner is nil")
	}

	// Deliver the runner via VMStartedMsg.
	cfg := &config.Config{DataFolder: t.TempDir()}
	runner := vm.NewVMRunner(vmObj, cfg, vm.RunConfig{}, false)
	startedMsg := VMStartedMsg{Runner: runner, VMName: vmObj.Name, VMID: vmObj.ID}
	updated, startCmd := m.Update(startedMsg)
	m = updated.(*VMRunningModel)
	if m.runner != runner {
		t.Fatal("expected runner to be set after VMStartedMsg")
	}
	if startCmd == nil {
		t.Fatal("expected VMStartedMsg to arm runner-dependent flows")
	}

	startMsg := startCmd()
	startBatch, ok := startMsg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("expected batch from VMStartedMsg, got %T", startMsg)
	}
	if len(startBatch) != 3 {
		t.Fatalf("expected seed+exit+metrics (3 cmds), got %d", len(startBatch))
	}

	// First command is seedAndSubscribe: returns LogSeedMsg with subscription.
	seedResult := startBatch[0]()
	seedMsg, ok := seedResult.(LogSeedMsg)
	if !ok {
		t.Fatalf("expected LogSeedMsg from seed command, got %T", seedResult)
	}
	if seedMsg.LogSub == nil {
		t.Fatal("expected LogSeedMsg to carry a live log subscription")
	}

	updated, logCmd := m.Update(seedMsg)
	m = updated.(*VMRunningModel)
	if m.logSub == nil {
		t.Fatal("expected LogSeedMsg to install log subscription")
	}
	if logCmd == nil {
		t.Fatal("expected LogSeedMsg to re-arm waitForLog")
	}

	// Feeding a VMLogMsg must append and re-arm waitForLog.
	updated, logCmd = m.Update(VMLogMsg{Line: "hello from qemu"})
	m = updated.(*VMRunningModel)
	if logCmd == nil {
		t.Fatal("expected VMLogMsg to re-arm waitForLog")
	}
	if len(m.logLines) != 1 || m.logLines[0] != "hello from qemu" {
		t.Fatalf("unexpected logLines after VMLogMsg: %#v", m.logLines)
	}
	if !strings.Contains(m.View().Content, "hello from qemu") {
		t.Error("expected log line to be rendered in the view")
	}

	// Duplicate VMStartedMsg must not arm duplicate chains.
	_, dupCmd := m.Update(startedMsg)
	if dupCmd != nil {
		t.Error("expected duplicate VMStartedMsg to be a no-op for command arming")
	}
}

// TestVMLogViewportPreservesScrollWhenNotAtBottom verifies auto-scroll only
// happens when the user was already at the bottom.
func TestVMLogViewportPreservesScrollWhenNotAtBottom(t *testing.T) {
	vmObj := &domain.VM{Name: "log-vm", ID: "log-1"}
	m := &VMRunningModel{
		vm:          vmObj,
		maxLogLines: 500,
		status:      "running",
		ready:       true,
		width:       80,
		height:      12,
	}
	m.vp = viewport.New(viewport.WithWidth(80), viewport.WithHeight(5))
	for i := 0; i < 40; i++ {
		updated, _ := m.Update(VMLogMsg{Line: fmt.Sprintf("log line %02d with some text", i)})
		m = updated.(*VMRunningModel)
	}
	if m.vp.YOffset() == 0 {
		t.Fatal("precondition failed: log content should require scrolling")
	}

	// User scrolls up to the top.
	m.vp.SetYOffset(0)
	updated, _ := m.Update(VMLogMsg{Line: "new line while scrolled up"})
	m = updated.(*VMRunningModel)
	if m.vp.YOffset() != 0 {
		t.Errorf("expected scroll offset to stay at 0, got %d", m.vp.YOffset())
	}

	// When at the bottom, a new line keeps the view pinned to the bottom.
	m.vp.GotoBottom()
	prevOffset := m.vp.YOffset()
	updated, _ = m.Update(VMLogMsg{Line: "new line while at bottom"})
	m = updated.(*VMRunningModel)
	if !m.vp.AtBottom() {
		t.Error("expected viewport to remain at bottom when it was already at bottom")
	}
	if m.vp.YOffset() <= prevOffset {
		t.Errorf("expected viewport offset to advance from %d, got %d", prevOffset, m.vp.YOffset())
	}
}

// TestCtrlCQuitsFromActiveSubView verifies Ctrl+C is handled globally instead
// of being swallowed by the active form.
func TestCtrlCQuitsFromActiveSubView(t *testing.T) {
	m := setupTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	sub, err := m.viewRegistry.Activate(ViewCPUOptions, m)
	if err != nil {
		t.Fatalf("activate CPU options: %v", err)
	}
	sub.SetSize(96, 24)
	m.currentView = ViewCPUOptions

	model, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = model.(*MainModel)
	if !m.quitting {
		t.Error("expected Ctrl+C to set quitting in active sub-view")
	}
	if cmd == nil {
		t.Fatal("expected Ctrl+C to return tea.Quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("expected tea.Quit command, got %T", cmd())
	}
}

// TestFormFocusIndexStaysSyncedWithModel verifies handlers that mutate the
// model's CurrentIndex directly keep the ScrollableForm highlight aligned.
func TestFormFocusIndexStaysSyncedWithModel(t *testing.T) {
	fm := NewVMFormModel(createTestVMManager(t))
	sf := form.NewScrollableForm(fm)
	sf.SetSize(80, 24)

	// VMFormModel's HandleEnter on a text field advances focus internally.
	model, _ := sf.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	sf = model.(*form.ScrollableForm)
	if sf.FocusIndex() != fm.CurrentIndex() {
		t.Errorf("focus desync: ScrollableForm=%d model=%d", sf.FocusIndex(), fm.CurrentIndex())
	}
	if sf.FocusIndex() == 0 {
		t.Error("expected focus to advance from first text field")
	}
}

// TestVMFormValidationErrorsAreRenderedAndGateSave verifies invalid VM form
// input blocks save and shows errors on the production framework path.
func TestVMFormValidationErrorsAreRenderedAndGateSave(t *testing.T) {
	m := setupTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	sub, err := m.viewRegistry.Activate(ViewVMCreate, m)
	if err != nil {
		t.Fatalf("activate VM create: %v", err)
	}
	sub.SetSize(96, 24)
	m.currentView = ViewVMCreate

	vmc := sub.(*VMCreateModel)
	fm := vmc.form.Model().(*VMFormModel)
	fm.vmName = ""
	fm.macAddress = "not-a-mac"

	// Focus the Save button via framework focus index.
	for i, p := range fm.BuildPositions() {
		if p.Key == "save" {
			vmc.form.SetFocusIndex(i)
			break
		}
	}
	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = model.(*MainModel)
	if cmd != nil {
		t.Errorf("expected save to be blocked by validation, got cmd")
	}
	if m.currentView != ViewVMCreate {
		t.Errorf("expected to stay on VM create form, got %s", m.currentView)
	}
	content := m.View().Content
	if !strings.Contains(content, "VM name cannot be empty") {
		t.Errorf("expected VM name error in view, got:\n%s", content)
	}
	if !strings.Contains(content, "Expected format") {
		t.Errorf("expected MAC error in view, got:\n%s", content)
	}
	if _, ok := fm.errors["vmName"]; !ok {
		t.Error("expected vmName error to be stored under its field key")
	}
	if fm.CurrentIndex() != 0 {
		t.Errorf("expected focus to move to first invalid field, got %d", fm.CurrentIndex())
	}
}

// TestCPUOptionsVendorIDValidationGatesSave verifies CPU options validation is
// applied on the framework save path and the field error is rendered.
func TestCPUOptionsVendorIDValidationGatesSave(t *testing.T) {
	m := setupTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	sub := NewCPUOptionsModel(m.configRepo)
	m.viewRegistry.SetActiveModel(m.viewRegistry.GetDef(ViewCPUOptions), sub)
	sub.SetSize(96, 24)
	m.currentView = ViewCPUOptions

	fm := sub.Form()
	vendorIdx := -1
	saveIdx := -1
	for i, p := range fm.BuildPositions() {
		switch p.Key {
		case "VendorID":
			vendorIdx = i
		case "save":
			saveIdx = i
		}
	}
	if vendorIdx < 0 || saveIdx < 0 {
		t.Fatalf("expected VendorID and save positions, got vendor=%d save=%d", vendorIdx, saveIdx)
	}

	fm.setStringField("VendorID", "short")
	sub.form.SetFocusIndex(saveIdx)
	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = model.(*MainModel)
	if cmd != nil {
		t.Error("expected invalid VendorID to block save")
	}
	if m.currentView != ViewCPUOptions {
		t.Errorf("expected to stay on CPU options form, got %s", m.currentView)
	}
	if _, ok := fm.errors["VendorID"]; !ok {
		t.Error("expected VendorID validation error to be stored")
	}
	if fm.CurrentIndex() != vendorIdx {
		t.Errorf("expected focus to move to VendorID field (%d), got %d", vendorIdx, fm.CurrentIndex())
	}
	if sub.form.FocusIndex() != vendorIdx {
		t.Errorf("expected wrapper focus synced to VendorID field (%d), got %d", vendorIdx, sub.form.FocusIndex())
	}
	var saved domain.CPUOptions
	if err := m.configRepo.GetConfig("cpu_options", &saved); err == nil && saved.VendorID == "short" {
		t.Error("invalid VendorID was persisted")
	}
	if !strings.Contains(m.View().Content, "must be exactly 12 characters") {
		t.Errorf("expected VendorID error rendered in form view, got:\n%s", m.View().Content)
	}

	// Fixing the value allows the save path to complete and persist.
	fm.setStringField("VendorID", "TestVendor12")
	sub.form.SetFocusIndex(saveIdx)
	model, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = model.(*MainModel)
	if cmd == nil {
		t.Fatal("expected valid VendorID to allow save")
	}
	if _, ok := cmd().(CPUOptionsUpdatedMsg); !ok {
		t.Error("expected CPUOptionsUpdatedMsg from valid save")
	}
	saved = domain.CPUOptions{}
	if err := m.configRepo.GetConfig("cpu_options", &saved); err != nil {
		t.Fatalf("failed to load saved CPU options: %v", err)
	}
	if saved.VendorID != "TestVendor12" {
		t.Errorf("expected persisted VendorID TestVendor12, got %q", saved.VendorID)
	}
}

// TestLVCreateModelInitLoadsVolumeGroups verifies the production wrapper's
// Init returns the VG loading command and async results update the view.
func TestLVCreateModelInitLoadsVolumeGroups(t *testing.T) {
	sub := NewLVCreateModel(true, false)
	sub.SetSize(96, 24)

	cmd := sub.Init()
	if cmd == nil {
		t.Fatal("LVCreateModel.Init must return volume group loading command")
	}
	msg := cmd()
	if _, ok := msg.(lvVGsLoadedMsg); !ok {
		t.Fatalf("expected lvVGsLoadedMsg from Init, got %T", msg)
	}

	// Drive async VG result through MainModel.Update active registry path.
	m := setupTestModel(t)
	m.viewRegistry.SetActiveModel(m.viewRegistry.GetDef(ViewLVCreate), sub)
	m.currentView = ViewLVCreate
	model, _ := m.Update(lvVGsLoadedMsg{vgs: []VolumeGroup{{Name: "vg-test", Free: "100.00g", PVCount: 1}}})
	m = model.(*MainModel)

	fm := sub.Form().Model().(*LVCreateFormModel)
	if len(fm.volumeGroups) != 1 || fm.volumeGroups[0].Name != "vg-test" {
		t.Fatalf("expected VG loaded into form, got %#v", fm.volumeGroups)
	}
	if content := sub.View().Content; !strings.Contains(content, "vg-test") {
		t.Errorf("expected loaded VG to be rendered immediately, got:\n%s", content)
	}
}

// TestLVCreateValidationErrorsRenderedAndSpaceCreates verifies errors are
// visible and both Space and Enter return the create command.
func TestLVCreateValidationErrorsRenderedAndSpaceCreates(t *testing.T) {
	sub := NewLVCreateModel(true, false)
	sub.SetSize(96, 24)
	fm := sub.Form().Model().(*LVCreateFormModel)

	// Focus Create button (last-but-one position) and press Space with no VG.
	var createIdx int = -1
	for i, p := range fm.BuildPositions() {
		if p.Key == "create" {
			createIdx = i
			break
		}
	}
	if createIdx < 0 {
		t.Fatal("create button not found")
	}
	sub.Form().SetFocusIndex(createIdx)
	model, cmd := sub.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	sub = model.(*LVCreateModel)
	if cmd != nil {
		t.Error("expected invalid LV form to block create on Space")
	}
	if !strings.Contains(sub.View().Content, "Volume Group is required") {
		t.Errorf("expected LV validation error in view, got:\n%s", sub.View().Content)
	}
	if pos := fm.BuildPositions()[fm.CurrentIndex()]; pos.Key != "vg" {
		t.Errorf("expected focus to move to first error field 'vg', got %q", pos.Key)
	}
	if sub.Form().FocusIndex() != fm.CurrentIndex() {
		t.Errorf("expected wrapper focus synced to %d, got %d", fm.CurrentIndex(), sub.Form().FocusIndex())
	}

	// Provide valid data; Space on Create must return the create command.
	fm.volumeGroups = []VolumeGroup{{Name: "vg-test", Free: "100.00g", PVCount: 1}}
	fm.vgIndex = 0
	fm.volumeName = "data"
	fm.sizeValue = "10"
	sub.Form().SetFocusIndex(createIdx)
	model, cmd = sub.Update(tea.KeyPressMsg{Code: tea.KeySpace})
	sub = model.(*LVCreateModel)
	if cmd == nil {
		t.Fatal("expected Space on Create to return command")
	}
	if _, ok := cmd().(LVCreateUpdatedMsg); !ok {
		t.Errorf("expected LVCreateUpdatedMsg from Space create")
	}

	// Enter on Create also returns the create command.
	model, cmd = sub.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	sub = model.(*LVCreateModel)
	if cmd == nil {
		t.Fatal("expected Enter on Create to return command")
	}
	if _, ok := cmd().(LVCreateUpdatedMsg); !ok {
		t.Errorf("expected LVCreateUpdatedMsg from Enter create")
	}
}

// TestStartStopScriptFileBrowserRoutingThroughMainModel verifies the file
// browser renders, routes messages, and Esc cancels the browser rather than
// the whole sub-view.
func TestStartStopScriptFileBrowserRoutingThroughMainModel(t *testing.T) {
	m := setupTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	sub, err := m.viewRegistry.Activate(ViewStartStopScript, m)
	if err != nil {
		t.Fatalf("activate start/stop script: %v", err)
	}
	sub.SetSize(96, 24)
	m.currentView = ViewStartStopScript
	ssm := sub.(*StartStopScriptModel)
	fm := ssm.Form()

	// Focus Browse on start script row and open file browser.
	for i, p := range fm.BuildPositions() {
		if p.Key == "start_browse" {
			ssm.form.SetFocusIndex(i)
			break
		}
	}
	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = model.(*MainModel)
	if cmd == nil {
		t.Fatal("expected file browser Init command")
	}
	// Execute Init command and feed DirectoryLoadedMsg through MainModel.
	model, _ = m.Update(cmd())
	m = model.(*MainModel)
	if !ssm.FileBrowserActive() {
		t.Fatal("expected file browser active after browse")
	}
	if view := ssm.View().Content; !strings.Contains(view, "Select File") {
		t.Errorf("expected file browser view to be rendered, got:\n%s", view)
	}

	// Esc must cancel the browser, not return to main menu.
	model, cancelCmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	m = model.(*MainModel)
	if m.currentView != ViewStartStopScript {
		t.Errorf("expected to remain in StartStopScript view, got %s", m.currentView)
	}
	if cancelCmd == nil {
		t.Fatal("expected Esc to cancel active file browser")
	}
	cancelMsg := cancelCmd()
	fsm, ok := cancelMsg.(FileSelectedMsg)
	if !ok || !fsm.Canceled {
		t.Fatalf("expected canceled FileSelectedMsg, got %T %#v", cancelMsg, cancelMsg)
	}
	model, _ = m.Update(fsm)
	m = model.(*MainModel)
	if ssm.FileBrowserActive() {
		t.Error("expected file browser cleared after cancel")
	}

	// Selecting a file routes through HandleMessage and updates the path.
	model, _ = m.Update(FileSelectedMsg{Path: "/media/dkvmdata/start-custom.sh"})
	m = model.(*MainModel)
	if fm.config.StartScript != "/media/dkvmdata/start-custom.sh" {
		t.Errorf("expected start path updated, got %q", fm.config.StartScript)
	}
	if !strings.Contains(ssm.View().Content, "/media/dkvmdata/start-custom.sh") {
		t.Error("expected updated script path rendered immediately")
	}

	// Manual path entry still works through the framework.
	for i, p := range fm.BuildPositions() {
		if p.Key == "start_path" {
			ssm.form.SetFocusIndex(i)
			break
		}
	}
	for _, ch := range "manual.sh" {
		model, _ = m.Update(tea.KeyPressMsg{Code: ch, Text: string(ch)})
		m = model.(*MainModel)
	}
	if !strings.HasSuffix(fm.config.StartScript, "manual.sh") {
		t.Errorf("expected manual typing to update path, got %q", fm.config.StartScript)
	}
}

// TestCtrlCInFileBrowserCancelsNotQuits verifies the global Ctrl+C path
// delegates to an active file browser so it cancels the picker instead of
// quitting the application or leaving the sub-view.
func TestCtrlCInFileBrowserCancelsNotQuits(t *testing.T) {
	m := setupTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	sub, err := m.viewRegistry.Activate(ViewStartStopScript, m)
	if err != nil {
		t.Fatalf("activate start/stop script: %v", err)
	}
	sub.SetSize(96, 24)
	m.currentView = ViewStartStopScript
	ssm := sub.(*StartStopScriptModel)
	fm := ssm.Form()

	for i, p := range fm.BuildPositions() {
		if p.Key == "start_browse" {
			ssm.form.SetFocusIndex(i)
			break
		}
	}
	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = model.(*MainModel)
	if cmd == nil {
		t.Fatal("expected file browser Init command")
	}
	model, _ = m.Update(cmd())
	m = model.(*MainModel)
	if !ssm.FileBrowserActive() {
		t.Fatal("expected file browser active after browse")
	}

	model, cancelCmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = model.(*MainModel)
	if m.quitting {
		t.Error("expected Ctrl+C in file browser not to quit")
	}
	if m.currentView != ViewStartStopScript {
		t.Errorf("expected to remain in StartStopScript view, got %s", m.currentView)
	}
	if cancelCmd == nil {
		t.Fatal("expected Ctrl+C to cancel active file browser")
	}
	fsm, ok := cancelCmd().(FileSelectedMsg)
	if !ok || !fsm.Canceled {
		t.Fatalf("expected canceled FileSelectedMsg, got %#v", fsm)
	}
	model, _ = m.Update(fsm)
	m = model.(*MainModel)
	if ssm.FileBrowserActive() {
		t.Error("expected file browser cleared after Ctrl+C cancel")
	}
}

// TestSSHPasswordValidationErrorsAreRenderedAndFocusMoves verifies SSH form
// validation blocks apply, moves focus to the first error, and renders inline
// errors through the production framework path.
func TestSSHPasswordValidationErrorsAreRenderedAndFocusMoves(t *testing.T) {
	m := setupTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	sub, err := m.viewRegistry.Activate(ViewSSHPassword, m)
	if err != nil {
		t.Fatalf("activate SSH password: %v", err)
	}
	sub.SetSize(96, 24)
	m.currentView = ViewSSHPassword
	ssm := sub.(*SSHPasswordModel)
	fm := ssm.Form()
	ssm.form.SetFocusIndex(2) // Apply button

	model, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = model.(*MainModel)
	if cmd != nil {
		t.Error("expected invalid SSH password to block apply")
	}
	if m.currentView != ViewSSHPassword {
		t.Errorf("expected to stay on SSH password form, got %s", m.currentView)
	}
	if _, ok := fm.errors["newPassword"]; !ok {
		t.Error("expected newPassword validation error")
	}
	if _, ok := fm.errors["confirmPassword"]; !ok {
		t.Error("expected confirmPassword validation error")
	}
	if fm.CurrentIndex() != 0 {
		t.Errorf("expected focus to move to first error (0), got %d", fm.CurrentIndex())
	}
	if ssm.form.FocusIndex() != 0 {
		t.Errorf("expected wrapper focus synced to first error (0), got %d", ssm.form.FocusIndex())
	}
	content := m.View().Content
	if !strings.Contains(content, "Password is required") {
		t.Errorf("expected newPassword error rendered, got:\n%s", content)
	}
	if !strings.Contains(content, "Please confirm the password") {
		t.Errorf("expected confirmPassword error rendered, got:\n%s", content)
	}
}

// TestKernelAppliedMsgReachesActiveFormAndStatus verifies async kernel-apply
// results update the active form's own status line (stay in form) and status bar.
func TestKernelAppliedMsgReachesActiveFormAndStatus(t *testing.T) {
	m := setupTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	fm := &PCIPassthroughFormModel{
		devices:  nil,
		selected: map[string]bool{},
		errors:   map[string]string{},
	}
	sub := &PCIPassthroughModel{form: form.NewScrollableForm(fm)}
	m.viewRegistry.SetActiveModel(m.viewRegistry.GetDef(ViewPCIPassthrough), sub)
	sub.SetSize(96, 24)
	m.currentView = ViewPCIPassthrough

	model, _ := m.Update(PCIVFIOKernelAppliedMsg{Success: true})
	m = model.(*MainModel)
	if m.currentView != ViewPCIPassthrough {
		t.Errorf("expected to stay in PCI form after kernel apply, got %s", m.currentView)
	}
	if fm.kernelMsg == "" {
		t.Error("expected active form HandleMessage to receive kernel applied result")
	}
	if got := m.statusBar.GetMessage(); got != "vfio-pci.ids applied to kernel successfully" {
		t.Errorf("unexpected status bar message: %q", got)
	}
	if !strings.Contains(sub.View().Content, fm.kernelMsg) {
		t.Error("expected kernel apply status rendered in form viewport")
	}
}
