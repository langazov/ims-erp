// Command invoice-service handles invoices, suppliers and their bills, and time tracking.
package main

import (
	"time"

	"github.com/ims-erp/system/internal/service"
)

func main() {
	service.Main("invoice-service", func(env *service.Env) error {
		env.API.RegisterInvoices(env.Router)
		env.API.RegisterSuppliers(env.Router)
		env.API.RegisterBills(env.Router)
		env.API.RegisterTime(env.Router)
		if env.Config.EInvoicing.URL != "" {
			env.Every(20*time.Second, "send e-invoices", env.API.SendInvoices)
		}
		return nil
	})
}
