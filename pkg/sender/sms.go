package sender

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

func smsProvider() string {
	viper.BindEnv("SMS_PROVIDER")
	providerEnv := viper.Get("SMS_PROVIDER")
	if providerEnv == nil {
		return "kavenegar"
	}
	provider := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", providerEnv)))
	if provider == "" {
		return "kavenegar"
	}
	return provider
}

func SMSSender(receiver string, message string) error {
	switch smsProvider() {
	case "farazsms":
		return FarazSMSSender(receiver, message)
	case "kavenegar":
		return KavenegarSMSSender(receiver, message)
	default:
		err := fmt.Errorf("unsupported SMS provider: %s", smsProvider())
		fmt.Println(err.Error())
		return err
	}
}
