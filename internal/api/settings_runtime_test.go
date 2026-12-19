package api

import (
	"testing"
	"v/internal/config"
	"v/internal/notification"
	"v/internal/settings"
)

func TestSettingsTestEmailIsolated(t *testing.T) {
	live := notification.NewService(&notification.NotificationConfig{})
	r := &Router{notificationService: live, config: &config.Config{}}
	draft := &settings.SystemSettings{SMTPHost: "mail.example.invalid", SMTPPort: 465, SMTPUser: "admin@example.org", SMTPPassword: "draft", TelegramBotToken: "draft-token"}
	// Invalid recipient fails during message construction before network I/O.
	if err := r.sendTestEmail(draft, "invalid"); err == nil {
		t.Fatal("bad recipient accepted")
	}
	if live.CanSendEmail() || live.CanSendTelegram() {
		t.Fatal("test replaced live notification settings")
	}
}
