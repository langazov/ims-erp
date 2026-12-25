// Command analytics-service handles reports, activity, search and notifications.
package main

import "github.com/ims-erp/system/internal/service"

func main() {
	service.Main("analytics-service", func(env *service.Env) error {
		env.API.RegisterAnalytics(env.Router)
		return nil
	})
}
