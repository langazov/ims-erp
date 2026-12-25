// Command client-command-service changes clients.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	service.Main("client-command-service", func(env *service.Env) error {
		env.API.RegisterClientCommands(env.Router)
		return nil
	})
}
