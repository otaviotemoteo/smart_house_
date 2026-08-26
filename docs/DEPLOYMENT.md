# Deployment Guide — Oracle Cloud VPS

From zero to the dashboard on HTTPS, controllable from a phone over 4G.
Target: Oracle Cloud **Always Free** ARM VM running everything: Postgres (Docker),
Mosquitto, the Go backend (systemd), and Nginx serving the frontend + SSL —
with **access locked to your Tailscale network** (see §4).

Placeholders used below — replace them everywhere:

- `YOUR_DOMAIN` — e.g. `smarthome.example.com` (a DNS record you control)
- `VM_IP` — the VM's public IP
- `TAILSCALE_IP` — the VM's Tailscale IP (100.x.x.x, assigned in §4)
- strong passwords for `DB_PASSWORD` and the MQTT `esp32`/`backend` users

---

## 1. Create the VM (Oracle Cloud)

1. Create an account at [oracle.com/cloud/free](https://www.oracle.com/cloud/free/) (credit card required, not charged on Always Free).
2. **Compute → Instances → Create Instance**:
   - Image: **Ubuntu 22.04** (aarch64)
   - Shape: **Ampere A1 Flex** — 1 OCPU, 6 GB RAM (fits Always Free)
   - Add your SSH public key (`~/.ssh/id_ed25519.pub`)
3. Note the public IP after provisioning.

> Ampere capacity varies by region; if creation fails with "out of capacity",
> retry later or try another availability domain (see ADR-006).

DNS: create the A record for `YOUR_DOMAIN` now — where it points depends on the
certificate strategy you pick in **§4.4** (public IP for HTTP-01 renewal, or the
Tailscale IP for the fully-private setup). If unsure, point it at `VM_IP` for now.

## 2. Security List (Oracle firewall) — final state

**Networking → VCN → your subnet → Security List → Ingress Rules**, protocol TCP
unless noted. This is the **target** state; apply the SSH restriction only after
verifying Tailscale SSH works (§4.2) or you will lock yourself out:

| Port | Source | Purpose |
|------|--------|---------|
| 22 | `100.64.0.0/10` | SSH — Tailscale range only, **no public SSH** (§4.2) |
| 80 | `0.0.0.0/0` | Certbot ACME challenges only (everything else redirects) |
| 443 | `0.0.0.0/0` | HTTPS — Nginx then 403s anything that isn't a Tailscale peer |
| 1883 | `100.64.0.0/10` | MQTT — Tailscale range only (ESP32 path: §11) |
| 41641/UDP | `0.0.0.0/0` | Tailscale WireGuard — lets peers connect directly instead of falling back to relays |

Port **8080 (Go API) must not appear in the Security List at all** — Nginx
proxies to it on localhost; it is never exposed. Postgres (5432) stays bound to
localhost and is never opened either.

> Note: traffic from Tailscale peers arrives *inside* the encrypted WireGuard
> tunnel (UDP), so the `100.64.0.0/10` source rules on 22/1883 never match
> public packets — their practical effect is "closed to the internet, open via
> Tailscale", which is exactly the intent.

## 3. Base setup on the VM

```bash
ssh ubuntu@VM_IP

sudo apt update && sudo apt upgrade -y
sudo apt install -y nginx mosquitto mosquitto-clients certbot python3-certbot-nginx ufw

# Docker (for Postgres)
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker ubuntu && newgrp docker
```

ufw as a second layer mirroring §2 (Oracle's Security List is the first).
`tailscale0` doesn't exist yet — the interface rule becomes active after §4:

```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow in on tailscale0 comment 'everything over the tailnet (SSH, MQTT, ...)'
sudo ufw allow 80/tcp    comment 'ACME challenges + redirect'
sudo ufw allow 443/tcp   comment 'HTTPS (nginx geo-gates to tailnet)'
sudo ufw allow 41641/udp comment 'tailscale direct wireguard'
sudo ufw allow 22/tcp    comment 'TEMPORARY public SSH - removed in 4.2'
sudo ufw enable
sudo ufw status
```

## 4. Access Control — Tailscale

> **Why there is no login screen, JWT, or auth middleware in the Go backend:**
> access control for this system is *network-level by design*. Only devices
> enrolled in the owner's Tailscale network can reach Nginx (geo gate in §9),
> and the backend only listens on localhost behind Nginx. If you are reading
> the Go code looking for the auth layer — this section is it.

### 4.1 Install Tailscale on the VPS

```bash
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up --authkey=<your-auth-key>   # generate: admin console → Settings → Keys
tailscale ip -4                                # note the 100.x.x.x address = TAILSCALE_IP
```

Then in the [Tailscale admin console](https://login.tailscale.com/admin/machines):
open the VPS node's menu → **Disable key expiry** — otherwise the node is logged
out after the key's lifetime and everything becomes unreachable.

### 4.2 Verify tailnet SSH, then close public SSH

**Do not skip the verification step.** From a device on your tailnet:

```bash
ssh ubuntu@TAILSCALE_IP    # must work BEFORE closing port 22 to the world
```

Only after that works:

```bash
sudo ufw delete allow 22/tcp    # drop the temporary public SSH rule
```

…and in the Oracle Security List, edit the port-22 ingress rule source from
`0.0.0.0/0` to `100.64.0.0/10` (final state of §2). If you ever break Tailscale,
the rescue hatch is Oracle's **Console Connection** (Instance → Console
connection), which works without SSH.

### 4.3 Reaching the app: DNS & certificates

The geo gate (§9) only admits connections that *arrive through the tailnet* —
i.e. connections addressed to `TAILSCALE_IP`. Browsing to a name that resolves
to the public IP gets 403 by design. Pick one of these two coherent setups:

**Option 1 — private DNS record (recommended, works on phones):**
point the `YOUR_DOMAIN` A record at `TAILSCALE_IP` (a 100.x address in public
DNS is fine — it's simply unroutable for anyone outside your tailnet). Every
tailnet device then reaches `https://YOUR_DOMAIN` normally. Certbot's HTTP-01
challenge can no longer reach the server, so issue/renew the certificate with a
**DNS-01 challenge** instead (example for Cloudflare-managed DNS):

```bash
sudo apt install -y python3-certbot-dns-cloudflare
sudo certbot certonly --dns-cloudflare \
  --dns-cloudflare-credentials /root/.secrets/cloudflare.ini \
  -d YOUR_DOMAIN
```

(Other providers: see certbot's DNS plugins; a provider without API support can
use `certbot certonly --manual --preferred-challenges dns` and paste the TXT
record by hand at each renewal.) With DNS-01, port 80 is not needed for ACME.

**Option 2 — public DNS record (keeps plain HTTP-01 renewal):**
leave the A record on `VM_IP` and keep port 80 ACME-only as configured in §9.
Certbot renews normally. Tailnet devices access the app via the MagicDNS name
instead of `YOUR_DOMAIN`. Get a valid browser certificate for that name with
Tailscale's built-in Let's Encrypt integration (requires MagicDNS + HTTPS
enabled in the admin console → DNS):

```bash
sudo tailscale cert vps-hostname.your-tailnet.ts.net
# → writes vps-hostname.your-tailnet.ts.net.crt / .key (renew: re-run, e.g. monthly cron)
```

Add a second `server` block (or extra `server_name` + `ssl_certificate` pair)
for the `.ts.net` name using those files, and rebuild the frontend with
`VITE_API_URL=https://vps-hostname.your-tailnet.ts.net` etc.

> This guide's remaining sections assume **Option 1** (single name
> `YOUR_DOMAIN` everywhere). With Option 2, substitute the `.ts.net` name in
> the frontend build (§8) and firmware/broker references.

### 4.4 Granting access to a new device

- Install the Tailscale app on the device (iOS / Android / Linux / Windows / macOS).
- Sign in with the owner's account — or send a **reusable auth key** (admin
  console → Settings → Keys → *Reusable*) and run `tailscale up --authkey=<key>`.
- As soon as the device appears in the admin console's machine list, access is
  live: dashboard, SSH (if shared), MQTT. **No Nginx or VPS changes needed.**
- **To revoke access:** admin console → Machines → remove the device. Effect is
  immediate; nothing on the VPS to clean up.

## 5. PostgreSQL (Docker)

Bound to localhost only — never exposed to the internet:

```bash
docker run -d \
  --name smarthome-postgres \
  --restart unless-stopped \
  -e POSTGRES_USER=smarthome \
  -e POSTGRES_PASSWORD='CHANGE_ME_STRONG_DB_PASSWORD' \
  -e POSTGRES_DB=smarthome \
  -p 127.0.0.1:5432:5432 \
  -v smarthome-pgdata:/var/lib/postgresql/data \
  postgres:16-alpine
```

No manual schema step needed: the backend applies `schema.sql` automatically on
first boot (`EnsureSchema` in `internal/database/db.go`).

## 6. Mosquitto with authentication (Tailscale-bound)

Production never runs anonymous. Create two users:

```bash
sudo mosquitto_passwd -c /etc/mosquitto/passwd backend   # prompts for password
sudo mosquitto_passwd    /etc/mosquitto/passwd esp32     # prompts for password
```

`/etc/mosquitto/conf.d/smarthome.conf` — two listeners on 1883: one bound to the
Tailscale IP (the only path in from outside) and one on localhost for the Go
backend running on the same machine. The broker never listens on the public IP,
so public-internet connections are rejected at the socket level — before auth:

```conf
# Tailnet-facing listener — replace with this node's actual Tailscale IP
listener 1883 TAILSCALE_IP
allow_anonymous false
password_file /etc/mosquitto/passwd

# Local listener for the Go backend (same auth applies)
listener 1883 127.0.0.1
```

```bash
sudo systemctl restart mosquitto
sudo systemctl enable mosquitto

# sanity check (should print "ok")
mosquitto_sub -h localhost -u backend -P 'BACKEND_PASSWORD' -t 'test' -C 1 &
mosquitto_pub -h localhost -u backend -P 'BACKEND_PASSWORD' -t 'test' -m ok
```

> Mosquitto binds `TAILSCALE_IP` at startup, so it must start *after* Tailscale:
> `sudo systemctl edit mosquitto` → add
> `[Unit]` / `After=tailscaled.service` / `Wants=tailscaled.service`.

The repo's [mosquitto.conf](../mosquitto.conf) carries this production variant
as a commented block, next to the anonymous dev config.

## 7. Go backend (systemd service)

**Build locally** (cross-compile for the ARM VM — no Go needed on the VPS):

```bash
cd apps/backend
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/server-arm64 ./cmd/server
scp bin/server-arm64 ubuntu@TAILSCALE_IP:/tmp/
```

**On the VM** — binary, env file, unit:

```bash
sudo mkdir -p /opt/smarthome
sudo mv /tmp/server-arm64 /opt/smarthome/server
sudo chmod +x /opt/smarthome/server
```

`/etc/smarthome.env` (readable by root only — it holds credentials):

```env
DB_HOST=localhost
DB_PORT=5432
DB_USER=smarthome
DB_PASSWORD=CHANGE_ME_STRONG_DB_PASSWORD
DB_NAME=smarthome
MQTT_BROKER=localhost
MQTT_PORT=1883
MQTT_CLIENT_ID=smarthome-backend
API_PORT=8080
CORS_ORIGIN=https://YOUR_DOMAIN
```

```bash
sudo chmod 600 /etc/smarthome.env
```

> **TODO(backend):** production Mosquitto requires auth, and the backend
> currently connects anonymously — add `MQTT_USER`/`MQTT_PASSWORD` env vars plus
> `SetUsername`/`SetPassword` in `internal/mqtt/client.go` (small change) before
> going live. Until then, the localhost listener would need `allow_anonymous
> true` scoped to it — prefer the env-var fix.

`/etc/systemd/system/smarthome.service`:

```ini
[Unit]
Description=Smart Home backend (Go)
# Postgres runs in Docker and MQTT is local — start after both are up
After=network-online.target docker.service mosquitto.service
Wants=network-online.target

[Service]
ExecStart=/opt/smarthome/server
EnvironmentFile=/etc/smarthome.env
Restart=on-failure
RestartSec=3
User=ubuntu
# systemd captures stdout/stderr → journalctl
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now smarthome
systemctl status smarthome
curl http://localhost:8080/api/health     # → {"status":"ok"}
journalctl -u smarthome -f                # live logs
```

## 8. Frontend (static build served by Nginx)

**Build locally** with the production URLs baked in (Vite reads env at build time):

```bash
cd apps/frontend
VITE_API_URL=https://YOUR_DOMAIN VITE_WS_URL=wss://YOUR_DOMAIN/ws bun run build
scp -r dist/* ubuntu@TAILSCALE_IP:/tmp/frontend/
```

**On the VM:**

```bash
sudo mkdir -p /var/www/smarthome
sudo cp -r /tmp/frontend/* /var/www/smarthome/
sudo chown -R www-data:www-data /var/www/smarthome
```

## 9. Nginx (reverse proxy + static + WebSocket + Tailscale gate)

`/etc/nginx/sites-available/smarthome`. The `geo` block classifies every client
by source address: only peers arriving through the tailnet (CGNAT range
`100.64.0.0/10`) get `$tailscale_peer = 1`; everyone else is 403'd before a
single request reaches Go or the frontend. **No exceptions.**

```nginx
# Tailscale allowlist: 1 = request arrived from a tailnet peer, 0 = public internet
geo $tailscale_peer {
    default         0;
    100.64.0.0/10   1;
}

server {
    listen 80;
    server_name YOUR_DOMAIN;

    # Port 80 exists ONLY for Certbot's ACME HTTP-01 challenges (renewal).
    location ^~ /.well-known/acme-challenge/ {
        root /var/www/html;
    }

    # Everything else goes to 443 — and meets the Tailscale gate there.
    location / {
        return 301 https://$host$request_uri;
    }
}

server {
    listen 443 ssl;
    server_name YOUR_DOMAIN;

    # Managed by Certbot (§10) — paths appear after the first issuance:
    ssl_certificate     /etc/letsencrypt/live/YOUR_DOMAIN/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/YOUR_DOMAIN/privkey.pem;

    # ---- Tailscale gate: not a tailnet peer → 403, unconditionally ----
    if ($tailscale_peer = 0) {
        return 403;
    }

    # Frontend: static SPA build
    root /var/www/smarthome;
    index index.html;
    location / {
        # SPA fallback: unknown paths serve index.html, not 404
        try_files $uri $uri/ /index.html;
    }

    # REST API → Go backend on localhost
    location /api {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # WebSocket → same backend, plus the Upgrade handshake headers
    location /ws {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        # Backend pings every ~54s; 75s tolerates one missed cycle before
        # Nginx kills an idle tunnel.
        proxy_read_timeout 75s;
        proxy_send_timeout 75s;
    }
}
```

```bash
sudo ln -s /etc/nginx/sites-available/smarthome /etc/nginx/sites-enabled/
sudo rm -f /etc/nginx/sites-enabled/default
```

The 443 block references certificates that don't exist yet — get them in §10
before reloading, or comment the 443 block out for the first `nginx -t`.

## 10. SSL (Certbot / Let's Encrypt)

**Option 1 from §4.3 (A record → Tailscale IP):** issue via DNS-01 as shown
there, then:

```bash
sudo nginx -t && sudo systemctl reload nginx
sudo certbot renew --dry-run     # confirms the DNS plugin renews unattended
```

**Option 2 (public A record):** classic HTTP-01 — Certbot can also manage the
Nginx config for you:

```bash
sudo certbot --nginx -d YOUR_DOMAIN
```

If Certbot rewrites the 443 block, re-check that the `if ($tailscale_peer = 0)
{ return 403; }` gate is still present immediately after the `ssl_` directives —
re-add it if the tool moved things around, then:

```bash
sudo nginx -t && sudo systemctl reload nginx
systemctl list-timers | grep certbot     # auto-renewal timer active
```

Either way, the end state is: `https://` works **only** from tailnet devices;
everyone else gets 403 (or can't route to the IP at all under Option 1).

## 11. Connecting the ESP32 (it can't run Tailscale)

Microcontrollers can't join the tailnet natively — the client needs a real OS.
Two ways to get the ESP32's MQTT traffic to the broker:

### Option A — subnet router (recommended)

A small always-on Linux box **on the home network** (a Raspberry Pi is perfect)
joins the tailnet and advertises the home subnet; the ESP32 keeps speaking
plain MQTT on the LAN, and the Pi carries it into the tailnet. No firmware
*code* changes — only the broker address in `config.h`.

On the Raspberry Pi (home network, e.g. `192.168.1.0/24`):

```bash
curl -fsSL https://tailscale.com/install.sh | sh
# enable forwarding so the Pi can route for other devices
echo 'net.ipv4.ip_forward = 1' | sudo tee -a /etc/sysctl.d/99-tailscale.conf
echo 'net.ipv6.conf.all.forwarding = 1' | sudo tee -a /etc/sysctl.d/99-tailscale.conf
sudo sysctl -p /etc/sysctl.d/99-tailscale.conf
sudo tailscale up --advertise-routes=192.168.1.0/24
```

Then:

1. Admin console → Machines → the Pi → **Approve** the advertised route, and
   disable key expiry for the Pi too.
2. On the **VPS**: `sudo tailscale up --accept-routes` (Linux ignores subnet
   routes unless told to accept them — this lets broker replies find the ESP32).
3. On the **home router**: add a static route sending `100.64.0.0/10` via the
   Pi's LAN IP (e.g. `192.168.1.2`) — this is what lets the non-Tailscale ESP32
   reach a 100.x address. (Router can't do static routes? Fallback: run a plain
   TCP forward on the Pi — e.g. `socat TCP-LISTEN:1883,fork
   TCP:TAILSCALE_IP:1883` as a systemd unit — and point the firmware at the
   Pi's LAN IP instead.)
4. Firmware `config.h`:

```cpp
#define MQTT_BROKER   "TAILSCALE_IP"    // the VPS's 100.x address (or the Pi's LAN IP if using the socat fallback)
#define MQTT_PORT     1883
#define MQTT_USER     "esp32"
#define MQTT_PASSWORD "ESP32_MQTT_PASSWORD"
```

Reflash and watch it join:

```bash
make firmware   # pio run --target upload
make monitor    # expect: wifi connected → mqtt connected → state published
```

### Option B — direct from the home public IP (fallback, not implemented)

Keep the ESP32 connecting straight to the VPS on 1883 and open that port only
to your home connection's public IP: Oracle Security List → ingress rule, port
1883, source `HOME_PUBLIC_IP/32` (find it: `curl ifconfig.me` from home), plus
the matching `sudo ufw allow from HOME_PUBLIC_IP to any port 1883 proto tcp`.
The broker must then also listen on the public interface (add `listener 1883
VM_PRIVATE_IP` — auth still required).

**Caveat:** residential IPs rotate. When yours changes, MQTT silently dies
until you update the Security List rule (the firmware's fast-blink LED is the
symptom). That maintenance burden is why Option A is the recommended path.

## 12. Smoke test checklist

On the VM:

- [ ] `tailscale status` → VPS listed, no key expiry warning
- [ ] `docker ps` → smarthome-postgres **Up**
- [ ] `systemctl status mosquitto` → **active**; anonymous publish **fails**:
      `mosquitto_pub -h localhost -t x -m y` → connection refused / not authorized
- [ ] `systemctl status smarthome` → **active**; `journalctl -u smarthome | tail`
      shows `database connected` and `mqtt connected`
- [ ] `curl http://localhost:8080/api/health` → `{"status":"ok"}`

Access control (the new perimeter):

- [ ] From a device **on** the tailnet: `https://YOUR_DOMAIN` loads, padlock valid
- [ ] From a device **off** the tailnet (e.g. phone on 4G with Tailscale toggled
      off): same URL → **403** (Option 2) or unreachable (Option 1)
- [ ] `ssh ubuntu@VM_IP` from off-tailnet → times out; `ssh ubuntu@TAILSCALE_IP`
      from on-tailnet → works
- [ ] `mosquitto_pub -h VM_IP …` from off-tailnet → cannot connect

End-to-end:

- [ ] `curl https://YOUR_DOMAIN/api/health` (on-tailnet) → `{"status":"ok"}`
- [ ] `wscat -c wss://YOUR_DOMAIN/ws` (on-tailnet) connects and stays open
- [ ] Simulate a device against the production broker (on-tailnet):
      `mosquitto_pub -h TAILSCALE_IP -u backend -P 'BACKEND_PASSWORD' -t "home/demo/light/state" -m '{"device":"light","state":"on"}'`
      → card appears on the dashboard **without reloading**
- [ ] ESP32 serial monitor shows `mqtt connected` (via the subnet router path)
- [ ] Toggle on the dashboard → relay clicks → card updates within ~1s
- [ ] **The real test:** phone on 4G with the Tailscale app on → toggle → the
      LED at home turns on
- [ ] Reboot the VM (`sudo reboot`) → everything comes back by itself
      (Docker `--restart`, systemd units, tailscaled) and the dashboard recovers

## 13. Updating later

| What changed | Do |
|---|---|
| Backend code | rebuild arm64 binary → `scp` → `sudo systemctl restart smarthome` |
| Frontend | rebuild with the VITE_ vars → copy to `/var/www/smarthome` |
| Firmware | edit → `make firmware` (USB) — OTA updates are a future topic |
| Schema | new SQL is applied by EnsureSchema only on empty DBs; write migrations manually for live ones |
| Tailnet devices | add/remove in the Tailscale admin console — zero VPS changes |
