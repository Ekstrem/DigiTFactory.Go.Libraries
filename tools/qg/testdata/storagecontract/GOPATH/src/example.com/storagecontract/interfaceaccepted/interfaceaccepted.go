package interfaceaccepted

type CommandDbContext interface {
	Save() error
}
