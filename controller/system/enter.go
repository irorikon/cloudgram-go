package system

import "github.com/irorikon/cloudgram-go/service"

type ApiGroup struct {
	SystemAuthApi
	SystemApi
}

var (
	telegramService = service.ServiceGroupApp.TelegramServiceGroup.TelegramBotService
	channelService  = service.ServiceGroupApp.ChannelServiceGroup.ChannelService
	settingsService = service.ServiceGroupApp.SettingsServiceGroup.SettingsService
)
