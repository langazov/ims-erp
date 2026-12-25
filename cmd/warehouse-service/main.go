// Command warehouse-service handles warehouses, locations and operations.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	service.Main("warehouse-service", func(env *service.Env) error {
		env.API.RegisterWarehouses(env.Router)
		return nil
	})
}
