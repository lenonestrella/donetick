package config

import (
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// TestForkEmailNotificationsReadFromEnv mirrors LoadConfig's viper setup and
// checks that DT_FORK_EMAIL_NOTIFICATIONS reaches Config.Fork without any YAML key.
func TestForkEmailNotificationsReadFromEnv(t *testing.T) {
	load := func() Config {
		v := viper.NewWithOptions(viper.ExperimentalBindStruct())
		v.SetEnvPrefix("DT")
		v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
		v.AutomaticEnv()
		var cfg Config
		if err := v.Unmarshal(&cfg); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return cfg
	}

	if load().Fork.EmailNotifications {
		t.Fatal("expected email notifications off by default")
	}
	t.Setenv("DT_FORK_EMAIL_NOTIFICATIONS", "true")
	if !load().Fork.EmailNotifications {
		t.Fatal("expected DT_FORK_EMAIL_NOTIFICATIONS=true to turn email notifications on")
	}
}
