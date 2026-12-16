package definition

type BoundedContextDescription struct {
	ContextName         string
	MicroserviceVersion int
}

func NewBoundedContextDescription(contextName string, microserviceVersion int) BoundedContextDescription {
	return BoundedContextDescription{
		ContextName:         contextName,
		MicroserviceVersion: microserviceVersion,
	}
}
