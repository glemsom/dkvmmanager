// Package models provides the BubbleTea models for the DKVM Manager TUI
package models

import (
	tea "charm.land/bubbletea/v2"
	"github.com/glemsom/dkvmmanager/internal/tui/models/form"
	"github.com/glemsom/dkvmmanager/internal/vm"
)

// VMCreatedMsg is a message indicating a VM was successfully created
type VMCreatedMsg struct {
	VMName string
}

// VMCreateModel wraps the VM form in the ScrollableForm framework.
type VMCreateModel struct {
	form *form.ScrollableForm
}

// NewVMCreateModel creates a new VM creation model.
func NewVMCreateModel(vmManager *vm.Manager) *VMCreateModel {
	fm := NewVMFormModel(vmManager)
	return &VMCreateModel{
		form: form.NewScrollableForm(fm),
	}
}

// Init initializes the model.
func (m *VMCreateModel) Init() tea.Cmd {
	return m.form.Init()
}

// Update handles incoming messages.
func (m *VMCreateModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if fm, ok := m.form.Model().(*VMFormModel); ok {
		if fm.FileBrowserActive() {
			// Route picker results through the framework so focus/viewport
			// are synchronised after the form processes them.
			switch msg := msg.(type) {
			case DiskAddedMsg:
				return m.forwardToForm(msg)
			case FileSelectedMsg:
				if fm.addDiskModel != nil && fm.addDiskModel.active {
					inner, cmd := fm.addDiskModel.Update(msg)
					if ad, ok := inner.(*AddDiskModel); ok {
						fm.addDiskModel = ad
					}
					return m, cmd
				}
				return m.forwardToForm(msg)
			}
			// Route key events to the active picker and return its command
			// asynchronously. The resulting message comes back through Update
			// and is handled by the same picker or the form's HandleMessage.
			if fm.addDiskModel != nil && fm.addDiskModel.active {
				inner, cmd := fm.addDiskModel.Update(msg)
				if ad, ok := inner.(*AddDiskModel); ok {
					fm.addDiskModel = ad
				}
				return m, cmd
			}
			if fm.fileBrowser != nil && fm.fileBrowser.active {
				inner, cmd := fm.fileBrowser.Update(msg)
				if fb, ok := inner.(*FileBrowserModel); ok {
					fm.fileBrowser = fb
				}
				return m, cmd
			}
		}
	}

	inner, cmd := m.form.Update(msg)
	if sf, ok := inner.(*form.ScrollableForm); ok {
		m.form = sf
	}
	return m, cmd
}

// forwardToForm passes a message into the wrapped ScrollableForm so the
// VMFormModel can handle it through HandleMessage.
func (m *VMCreateModel) forwardToForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	inner, cmd := m.form.Update(msg)
	if sf, ok := inner.(*form.ScrollableForm); ok {
		m.form = sf
	}
	return m, cmd
}

// View returns the view for the model.
func (m *VMCreateModel) View() tea.View {
	if fm, ok := m.form.Model().(*VMFormModel); ok {
		if fm.addDiskModel != nil && fm.addDiskModel.active {
			return fm.addDiskModel.View()
		}
		if fm.fileBrowser != nil && fm.fileBrowser.active {
			return fm.fileBrowser.View()
		}
	}
	return m.form.View()
}

// SetSize forwards window resize to the underlying form.
func (m *VMCreateModel) SetSize(width, height int) { m.form.SetSize(width, height) }

// FileBrowserActive returns true if the form's file browser is active.
func (m *VMCreateModel) FileBrowserActive() bool {
	if fm, ok := m.form.Model().(*VMFormModel); ok {
		return fm.FileBrowserActive()
	}
	return false
}
