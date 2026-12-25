// Command product-service handles products, categories and prices.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	service.Main("product-service", func(env *service.Env) error {
		env.API.RegisterProducts(env.Router)
		return nil
	})
}
