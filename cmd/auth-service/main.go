// Command auth-service handles sign-in, users and roles.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	stop := func() {}
	service.Main("auth-service", func(env *service.Env) error {
		var err error
		if stop, err = service.UseAuth(env); err != nil {
			return err
		}
		env.API.RegisterAuth(env.Router)
		return nil
	})
	stop()
}
