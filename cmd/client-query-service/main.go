// Command client-query-service reads clients.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	service.Main("client-query-service", func(env *service.Env) error {
		env.API.RegisterClientQueries(env.Router)
		return nil
	})
}
