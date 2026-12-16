package noimport

// This package implements only the lookalike interface, so direct receiver
// mutation on its type must not be reported.
func (m *ChatAnemicModel) Rename(exported string) {
	m.Exported = exported
}
