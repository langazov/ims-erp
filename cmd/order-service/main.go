// Command order-service handles orders.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	service.Main("order-service", func(env *service.Env) error {
		env.API.RegisterOrders(env.Router)
		return nil
	})
}
