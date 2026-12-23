// Command invoice-service handles invoices.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	service.Main("invoice-service", func(env *service.Env) error {
		env.API.RegisterInvoices(env.Router)
		return nil
	})
}
