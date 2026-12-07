package ui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// rellaTheme keeps the form quiet: neutral text, one muted amber accent, no rainbow.
func rellaTheme() huh.Theme {
	return huh.ThemeFunc(func(bool) *huh.Styles {
		t := huh.ThemeBase(false)
		accent := lipgloss.Color("#C8A165")
		text := lipgloss.Color("#D6D3CE")
		muted := lipgloss.Color("#7D7A75")

		t.FieldSeparator = lipgloss.NewStyle().SetString("\n")
		t.Group.Base = lipgloss.NewStyle()

		for _, s := range []*huh.FieldStyles{&t.Focused, &t.Blurred} {
			s.Title = lipgloss.NewStyle().Foreground(text).Bold(true)
			s.Description = lipgloss.NewStyle().Foreground(muted)
			s.Option = lipgloss.NewStyle().Foreground(text)
			s.ErrorIndicator = lipgloss.NewStyle().Foreground(accent).SetString(" *")
			s.ErrorMessage = lipgloss.NewStyle().Foreground(accent)
			s.SelectSelector = lipgloss.NewStyle().Foreground(accent).SetString("› ")
			s.MultiSelectSelector = lipgloss.NewStyle().Foreground(accent).SetString("› ")
			s.SelectedPrefix = lipgloss.NewStyle().Foreground(accent).SetString("[x] ")
			s.UnselectedPrefix = lipgloss.NewStyle().Foreground(muted).SetString("[ ] ")
			s.TextInput.Prompt = lipgloss.NewStyle().Foreground(accent).SetString("› ")
			s.TextInput.Placeholder = lipgloss.NewStyle().Foreground(muted)
			s.TextInput.Text = lipgloss.NewStyle().Foreground(text)
			s.TextInput.Cursor = lipgloss.NewStyle().Foreground(accent)
			s.TextInput.CursorText = lipgloss.NewStyle().Foreground(text)
			s.NoteTitle = lipgloss.NewStyle().Foreground(text).Bold(true)
			s.Next = lipgloss.NewStyle().Foreground(muted)
			s.FocusedButton = lipgloss.NewStyle().Padding(0, 2).Foreground(muted)
			s.BlurredButton = lipgloss.NewStyle().Padding(0, 2).Foreground(muted)
		}
		t.Focused.Base = lipgloss.NewStyle().
			PaddingLeft(1).
			BorderStyle(lipgloss.NormalBorder()).
			BorderLeft(true).
			BorderForeground(accent)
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
	return huh.NewForm(groups...).WithTheme(rellaTheme()).WithKeyMap(keymap)
}
