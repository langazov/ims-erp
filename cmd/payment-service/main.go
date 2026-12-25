// Command payment-service handles payments.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	service.Main("payment-service", func(env *service.Env) error {
		env.API.RegisterPayments(env.Router)
		return nil
	})
}
