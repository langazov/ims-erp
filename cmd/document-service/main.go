// Command document-service handles documents.
package main

import (
	"time"

	"github.com/ims-erp/system/internal/service"
)

func main() {
	service.Main("document-service", func(env *service.Env) error {
		env.API.RegisterDocuments(env.Router)
		env.Every(5*time.Minute, "resume documents", env.API.ResumeDocuments)
		return nil
	})
}
