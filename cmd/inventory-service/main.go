// Command inventory-service handles stock.
package main

import (
	"time"

	"github.com/ims-erp/system/internal/service"
)

func main() {
	service.Main("inventory-service", func(env *service.Env) error {
		env.API.RegisterInventory(env.Router)
		env.Every(time.Minute, "expire reservations", env.API.ExpireReservations)
		return nil
	})
}
