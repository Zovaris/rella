package ui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// rellaTheme keeps the form quiet: pine for structure, rose for emphasis.
func rellaTheme() huh.Theme {
	return huh.ThemeFunc(func(bool) *huh.Styles {
		t := huh.ThemeBase(false)
		// Pine for structure, dusty rose for emphasis, neutral text everywhere else.
		pine := lipgloss.Color("#6F9E8E")
		rose := lipgloss.Color("#D6A0A8")
		text := lipgloss.Color("#E6E1DA")
		muted := lipgloss.Color("#8A857E")

		t.FieldSeparator = lipgloss.NewStyle().SetString("\n")
		t.Group.Base = lipgloss.NewStyle()

		for _, s := range []*huh.FieldStyles{&t.Focused, &t.Blurred} {
			s.Title = lipgloss.NewStyle().Foreground(rose).Bold(true)
			s.Description = lipgloss.NewStyle().Foreground(muted)
			s.Option = lipgloss.NewStyle().Foreground(text)
			s.ErrorIndicator = lipgloss.NewStyle().Foreground(rose).SetString(" *")
			s.ErrorMessage = lipgloss.NewStyle().Foreground(rose)
			s.SelectSelector = lipgloss.NewStyle().Foreground(pine).SetString("› ")
			s.MultiSelectSelector = lipgloss.NewStyle().Foreground(pine).SetString("› ")
			s.SelectedPrefix = lipgloss.NewStyle().Foreground(rose).SetString("[x] ")
			s.UnselectedPrefix = lipgloss.NewStyle().Foreground(muted).SetString("[ ] ")
			s.TextInput.Prompt = lipgloss.NewStyle().Foreground(pine).SetString("› ")
			s.TextInput.Placeholder = lipgloss.NewStyle().Foreground(muted)
			s.TextInput.Text = lipgloss.NewStyle().Foreground(text)
			s.TextInput.Cursor = lipgloss.NewStyle().Foreground(pine)
			s.TextInput.CursorText = lipgloss.NewStyle().Foreground(text)
			s.NoteTitle = lipgloss.NewStyle().Foreground(rose).Bold(true)
			s.Next = lipgloss.NewStyle().Foreground(pine)
			s.FocusedButton = lipgloss.NewStyle().Padding(0, 2).Foreground(muted)
			s.BlurredButton = lipgloss.NewStyle().Padding(0, 2).Foreground(muted)
		}
		t.Focused.Base = lipgloss.NewStyle().
			PaddingLeft(1).
			BorderStyle(lipgloss.NormalBorder()).
			BorderLeft(true).
			BorderForeground(pine)
		t.Blurred.Base = lipgloss.NewStyle().PaddingLeft(2)
		t.Help.ShortKey = lipgloss.NewStyle().Foreground(muted)
		t.Help.ShortDesc = lipgloss.NewStyle().Foreground(muted)
		t.Help.FullKey = lipgloss.NewStyle().Foreground(muted)
		t.Help.FullDesc = lipgloss.NewStyle().Foreground(muted)
		return t
	})
}

func newForm(groups ...*huh.Group) *huh.Form {
	keymap := huh.NewDefaultKeyMap()
	keymap.Quit = key.NewBinding(key.WithKeys("ctrl+c", "esc"))
	keymap.Text.NewLine = key.NewBinding(key.WithKeys("enter", "ctrl+j"), key.WithHelp("enter", "new line"))
	keymap.Text.Next = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next"))
	keymap.Text.Submit = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "submit"))
	return huh.NewForm(groups...).WithTheme(rellaTheme()).WithKeyMap(keymap)
}
