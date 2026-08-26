# Smart Home

A dashboard for the lights and switches in my own house. Open it on a phone,
see what is on, tap a switch, and a relay on the other side of the city clicks.
Nothing here was bought as a smart device: the parts are a microcontroller, a
relay and a lamp that was already on the wall.

**In one sentence:** you leave the house, remember you left a light on, open a
page on your phone, and turn it off.

---

## What it's for

The usual way to get this is to buy the ecosystem. New bulbs that only talk to
one brand's hub, a voice assistant in the living room, and an account with a
company that now knows when you go to bed. It costs money every time you want to
automate one more thing, and the day the vendor discontinues the hub your lamps
go back to being lamps. This is the other way: a microcontroller wired to a relay
in line with the lamp already on the wall, reporting to a server I run. A second
light means a second board.

The trade is that access is a network, not an account. There is no sign-up page
and no password, because there is no user table. You reach the dashboard by being
on my private network, and you get on that network because I added your device to
it. So I cannot send a guest a link, and granting access is something I do
outside the app. In exchange the public internet never reaches the dashboard at
all, and there is no login, session, password reset or account recovery to build,
get wrong or maintain. For one household that is a good trade. For anything with
real users it would not be.

The second trade is smaller and more visible: the switch refuses to lie. When you
tap it, the card flips right away, then says **waiting for device** until the
hardware itself confirms it moved. An app that flips the switch and assumes feels
faster. This one is occasionally slower and always right, which matters more when
the question is whether you actually turned off the stove light.

## What you actually do with it

**Once, per device.** Wire a board to a relay, put your Wi-Fi and the broker
address in its config file, and flash it. There is no screen where you register
the device. The first time it reports its state, it appears on the dashboard,
grouped under its room, and the database row is created by that first message.
Removing a device is unplugging it.

**Every day, for two seconds.** Open the dashboard. Every device is a card with
its name, its room, whether it is on, and how long ago that changed. Tap the
switch. That is the whole interaction, and it is designed for one thumb on a
phone that is already in your hand while you walk away from the door.

**Whenever something looks wrong.** The header carries a dot: green Online means
the live connection is open and what you are looking at is current, red Offline
means it is not and the page is showing you the last thing it knew. A card that
sits on **waiting for device** is telling you the command went out and the
hardware has not answered, which is a different problem from the page being
stale, and the difference is worth being able to see.

## The ideas behind it

- **The hardware is the source of truth, not the server.** The stored state
  changes only when the device confirms the switch on its own topic, and a toggle
  is answered with "accepted", never with "done", because at that moment the
  server does not know. Everything else follows from refusing to guess about a
  physical object.
- **A device announces itself, and none of it needs hardware to run.** There is
  no registration screen and no fixed device list: something publishing on the
  right topic exists. The broker cannot tell a microcontroller from a laptop
  either, so one terminal command exercises the entire path, which makes the
  physical half the last thing you need rather than the first.
- **State, not consumption.** It records what is on and when it changed. It does
  not measure watts, because the hardware in the wall does not measure watts.

## Who can use it

Anyone whose device is on my private network, and nobody else. There is no
registration, no roles and no per-user data: everyone on the network sees the
same house and can operate the same switches, which is the correct model for a
household and the wrong one for anything bigger. Adding a person means enrolling
their device on the network, and removing them means removing it there. The
server rejects everything else before it reaches the application at all.

## Where the data goes

Onto a small virtual machine that I rent, into a Postgres database that only I
have the credentials to. One row per device, holding the room, the name, the
current state and the moment it last changed. That is the whole schema. Nothing
leaves that machine, nothing is sent to a manufacturer, and there is no cloud
account attached to any of it.

---

## For developers

| Document | What's in it |
|---|---|
| [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) | Layers, data flow, and the decision records behind each choice |
| [`docs/SETUP.md`](docs/SETUP.md) | Prerequisites, running it locally, environment variables, troubleshooting |
| [`docs/API.md`](docs/API.md) | REST endpoints and the WebSocket contract |
| [`docs/MQTT_TOPICS.md`](docs/MQTT_TOPICS.md) | Topic schema, payloads, and simulating hardware |
| [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) | The VPS build: firewall, access control, systemd, Nginx, certificates |
| [`docs/GO_STYLE.md`](docs/GO_STYLE.md) | Which Uber Go Style Guide rules apply where, and which were skipped |

```bash
git clone https://github.com/otaviotemoteo/smart_house_.git
cd smart_house_
cp .env.example .env
docker compose up -d                        # Postgres + Mosquitto
(cd apps/backend  && go mod download && make run)
(cd apps/frontend && bun install && bun run dev)
make sim-on                                 # pretend to be an ESP32
```

ESP32 firmware in Arduino C++, Mosquitto as the broker, a single Go binary
serving REST, WebSocket and the MQTT listener, PostgreSQL for state, and a React
dashboard built with Vite.
