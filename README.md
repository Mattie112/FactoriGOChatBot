# FactoriGOChatBot

[![Go test and build](https://github.com/Mattie112/FactoriGOChatBot/actions/workflows/go.yml/badge.svg?branch=main)](https://github.com/Mattie112/FactoriGOChatBot/actions/workflows/go.yml)
[![Latest release](https://img.shields.io/github/v/release/Mattie112/FactoriGOChatBot)](https://github.com/Mattie112/FactoriGOChatBot/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/Mattie112/FactoriGOChatBot)](go.mod)
[![Lint](https://github.com/Mattie112/FactoriGOChatBot/actions/workflows/lint.yml/badge.svg?branch=main)](https://github.com/Mattie112/FactoriGOChatBot/actions/workflows/lint.yml)
[![Docker pulls](https://img.shields.io/docker/pulls/mattie112/factorigo-chat-bot)](https://hub.docker.com/r/mattie112/factorigo-chat-bot)
[![License](https://img.shields.io/github/license/Mattie112/FactoriGOChatBot)](LICENSE)
[![The factory must grow](https://img.shields.io/badge/the%20factory-must%20grow-orange)](https://factorio.com)

A Discord chatbot for Factorio written in Golang

This bot will work without mods. It supports chat messages and player join/quit. If you want to be able to see more
information on Discord you can use the [companion mod](https://mods.factorio.com/mod/FactoriGOChatBot-companion) OR if
you don't want to use mods you can manually edit your save game!

You can run this bot in Windows, Unix or [Docker](https://hub.docker.com/r/mattie112/factorigo-chat-bot )!

## Requirements / set-up discord bot

### Create a bot
You will need to create your own 'bot' (application).

- Go to: https://discord.com/developers/applications
- Click 'New Application'
- Give the bot a name
- Go to the 'Bot' tab
- Click 'Add Bot'
- Enabled 'Message Content Intent'
- Generate token

### Invite the bot
- Go to the 'General Information' tab and get your application ID
- Go to: https://discord.com/oauth2/authorize?client_id={appid}&permissions=377957370944&scope=bot (Replace `{appid}` with your application ID)
- Then login and add the bot to your server

### Get channel ID

This bot uses a channel ID. In order to see this you need to set your Discord client to 'Developer Mode' (
settings/apperance). With this setting enabled you can right-click on a channe and copy the ID.

## Configuration

### Factorio

You will need to launch your (headless) factorio with the following flags:

```
--rcon-port xx
--rcon-password xx
--console-log /path/to/chatlog (this can also be simply console.log for a file in your servers main directory)
```

RCON is required in order to send messages TO the Factorio server.

If you run your server with a management tool please refer to that documentation. For
example [factorio-server-manager](https://github.com/OpenFactorioServerManager/factorio-server-manager) has a `chat-log`
option (= `--console-log`)

### Bot

This bot uses environment variable to configure. Or an `.env` file in the same directory as the executable.

Here is a list of all variables available:

```
LOG_LEVEL=info (optional) # This is the log level (debug, info, warning, error), when submitting a bug please set this to debug
DISCORD_TOKEN=xx # The Discord Authentication token for your bot
DISCORD_CHANNEL_ID=xx # The Discord channel ID 
RCON_IP=xx # The IP of your Factorio server, a hostname is also allowed
RCON_PORT=xx # The rcon port
RCON_PASSWORD=xx # The rcon password
FACTORIO_LOG=C:\Users\xx\AppData\Roaming\Factorio\console.log (Unix path also supported) # Path to the chat log (--console-log)
MOD_LOG=C:\Users\xx\AppData\Roaming\Factorio\script-output\factorigo-chat-bot\factorigo-chat-bot.log (Optional) # If you use the companion mod supply the path to that log file here
POLL_LOG=false # If this is set, logs will be polled instead of using inotify. This may be required with docker depending on your storage setup
ALL_ROCKET_LAUNCHES=false # By default it will say only some rocket launches (1, 10, 100 etc). If you want to see all set this to true
ACHIEVEMENT_MODE=true # Set `false` for nicer text-layout (and possible some special commands in the future), we need to execute commands `/silent-command game.print(...)`. THIS WILL DISABLE ACHIEVEMENTS.
SEND_GPS_PING=false # If this is set, the bot will send all GPS/Location pings to Discord. Otherwise pings are ignored and locations are removed from chat messages
SEND_JOIN_LEAVE=true # Set to false if you don't want join/leave events to be send to Discord
```
When using docker: don't forget to also mount/bind the log-files to your container. Make sure these files exist before you
start the container, otherwise Docker creates a directory with that name and the bot will not start.

## Achievements
(See config options above)

Nicer layout: not compabitle with achivements
![Achievements](./docs/imgs/achievement_off.png)

Default layout (and commands disabled): compatible with achievements
![Achievements](./docs/imgs/achievement_on.png)

With `ACHIEVEMENT_MODE=false`, Factorio does not run the first command on a save: it only warns that commands disable
achievements. So the first message from Discord (usually "FactoriGO Chat Bot is online!") is not shown in the game, all
messages after that are. This happens once per save, as long as the game has been saved afterwards.

## Commands

You can use these commands in the Discord channel of the bot:

- `!online`: the number of players that are online
- `!seed`: the seed of the map
- `!evolution`: the evolution factor of the enemies
- `ping`: the bot replies with "Pong!", to check if it is running (this is not sent to Factorio)

The bot replies with "Unknown" when it cannot reach Factorio.

## Installation

### Binaries (Windows / Unix)

Simply download the Unix or Windows binary from this repo and run the executeable. For Unix there is also an ARM
binary (`factorigo-chat-bot-unix-arm64`), for example for a Raspberry Pi (64-bit). You will need to pass some
configuration. You can either create a file called `.env` (keep it in the same directory as the executable) or create a
script that first sets these variables. For example in Windows a `.bat` file cound be created with the following:

```
set LOG_LEVEL=info
set DISCORD_TOKEN=xx
(etc)
factorigo-chat-bot.exe
```

### Docker

Get the image from https://hub.docker.com/r/mattie112/factorigo-chat-bot and run it with the variables as listed above.
The image is available for `amd64` and `arm64`, Docker picks the right one automatically.

Example command:

```
docker run -d --name='factorigo-chat-bot' -e 'LOG_LEVEL'='info' -e 'DISCORD_TOKEN'='xx.xx.xx-xx-xx' -e 'DISCORD_CHANNEL_ID'='xx' -e 'RCON_IP'='192.168.100.xx' -e 'RCON_PORT'='34198' -e 'RCON_PASSWORD'='xx' -e 'FACTORIO_LOG'='/opt/project/factorio.log' -e 'MOD_LOG'='/opt/project/factorigo-chat-bot.log' -v '/mnt/user/appdata/fsm_factorio/console.log':'/opt/project/factorio.log':'rw' -v '/mnt/user/appdata/fsm_factorio/script-output/factorigo-chat-bot/factorigo-chat-bot.log':'/opt/project/factorigo-chat-bot.log':'rw' 'mattie112/factorigo-chat-bot:latest'
```

### Unraid

Do you use Unraid? Let me know then I can see if I can provide a template!

### Build from source

```
Unix:
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-X main.VERSION=$(git rev-parse --short HEAD) -X main.BUILDTIME=`date -u +%Y%m%d.%H%M%S`" -o ./bin/linux-amd64/factorigo-chat-bot
Unix (ARM):
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "-X main.VERSION=$(git rev-parse --short HEAD) -X main.BUILDTIME=$(date -u +%Y%m%d.%H%M%S)" -o ./bin/linux-arm64/factorigo-chat-bot
Windows:
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-X main.VERSION=$(git rev-parse --short HEAD) -X main.BUILDTIME=$(date -u +%Y%m%d.%H%M%S)" -o ./bin/factorigo-chat-bot.exe
```

If you don't have a build environment:
Run: `docker-compose run --rm builder` then copy/paste the commands listed above

In order to build a docker image, first run the commands above and then:

- `docker build -t mattie112/factorigo-chat-bot:latest .` (this uses the Unix binary that matches your machine)
- `docker push mattie112/factorigo-chat-bot:latest`

Or to build (and push) the image for both architectures at once:

- `docker buildx build --platform linux/amd64,linux/arm64 -t mattie112/factorigo-chat-bot:latest --push .`

## Extra data supported:

(With companion mod)

- Research started / finished
- Player deaths
- Rocket launched

## Extra data without mod

If you don't want to use my companion mod you can also manually edit your save file to get the extra data!

- Extract your factorio save/zip file
- Add the contents of [control.lua](https://github.com/Mattie112/FactoriGOChatBot-companion/blob/main/control.lua) to
  the `control.lua` in your save
- Re-zip your save file
