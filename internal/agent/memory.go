package agent

type Memory interface {
	Get(userId string) (string, error)
	Add(userId string, newMemory string) error
	Update(userId string, newMemory string) error
	Delete(userId string, newMemory string) error
	FullClean(userId string) error
}
