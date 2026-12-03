package config

// ForkConfig groups settings that exist only in the lenonestrella/donetick
// fork. Every field is off by default, so the app behaves like upstream unless
// a fork flag is set. Each flag is documented in FORK.md.
//
// Env vars need no YAML key: LoadConfig enables viper.ExperimentalBindStruct,
// so AutomaticEnv binds every struct field (DT_FORK_<FIELD>).
type ForkConfig struct {
	// EmailNotifications adds Email to the notification channels a user can
	// pick. Env: DT_FORK_EMAIL_NOTIFICATIONS. Takes effect only when email
	// sending is configured (see forkemail.Enabled).
	EmailNotifications bool `mapstructure:"email_notifications" yaml:"email_notifications"`
}
