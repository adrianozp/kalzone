package resources

import (
	"time"

	"github.com/adrianozp/kalzone/app/resources/overview/entities"
)

type ResourceDTO struct {
	Kind        string    `json:"kind"`
	Name        string    `json:"name"`
	Environment string    `json:"environment"`
	Attached    []string  `json:"attached"`
	CreatedAt   time.Time `json:"created_at"`
}

func toDTO(r entities.Resource) ResourceDTO {
	attached := r.Attached
	if attached == nil {
		attached = []string{}
	}
	return ResourceDTO{
		Kind: string(r.Kind), Name: r.Name, Environment: r.Environment,
		Attached: attached, CreatedAt: r.CreatedAt,
	}
}

func resourceKey(r entities.Resource) string {
	return string(r.Kind) + "/" + r.Environment + "/" + r.Name
}
