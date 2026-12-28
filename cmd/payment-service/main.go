// Command payment-service handles payments.
package main

import (
	"time"

	"github.com/ims-erp/system/internal/service"
)

func main() {
	service.Main("payment-service", func(env *service.Env) error {
		env.API.RegisterPayments(env.Router)
		env.API.RegisterBank(env.Router)
		env.Every(5*time.Second, "match bank transactions", env.API.MatchBankLines)
		if env.Config.Payments.StripeSecretKey != "" {
			env.Every(3*time.Second, "handle messages from Stripe", env.API.HandleStripeEvents)
			env.Every(time.Hour, "compare with Stripe", env.API.SyncStripe)
		}
		return nil
	})
}
