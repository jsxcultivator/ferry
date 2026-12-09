# Reverse proxies

Ferry binds `127.0.0.1:8080` by default and expects a reverse proxy in
front for anything reachable off the box. Three things matter for Ferry
specifically, beyond a normal reverse-proxy setup:

1. **WebSocket upgrade** for the terminal (`/api/terminals/*/ws`).
2. **Request buffering off** (or at least a high body-size limit) for
   chunked uploads — Ferry already chunks at `FERRY_UPLOAD_CHUNK_BYTES`
   (default 8 MiB per request), but the proxy must not buffer the whole
   request body before forwarding it, and must allow bodies of at least
   that chunk size.
3. **Long read timeouts** on the terminal path — it's a long-lived
   connection, not a request/response call.

Set `FERRY_TRUSTED_PROXIES` to the proxy's address (so `X-Forwarded-For` /
`X-Forwarded-Proto` are honored) and `FERRY_ORIGINS` if the public hostname
differs from what Ferry itself sees as `Host`.

## Nginx

```nginx
server {
    listen 443 ssl http2;
    server_name files.example.com;

    ssl_certificate     /etc/letsencrypt/live/files.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/files.example.com/privkey.pem;

    client_max_body_size 16m;          # headroom above FERRY_UPLOAD_CHUNK_BYTES
    proxy_request_buffering off;       # stream chunks straight through

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # Terminal: WebSocket upgrade + long timeouts
    location /api/terminals/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 1h;
        proxy_send_timeout 1h;
    }
}

server {
    listen 80;
    server_name files.example.com;
    return 301 https://$host$request_uri;
}
```
Set `FERRY_TRUSTED_PROXIES=127.0.0.1/32,::1/128` and `FERRY_ORIGINS=https://files.example.com`.

## Caddy

Caddy gets WebSocket upgrade, HTTP/1.1 keep-alive and automatic HTTPS for free:

```caddyfile
files.example.com {
    reverse_proxy 127.0.0.1:8080 {
        header_up X-Forwarded-Proto {scheme}
    }
}
```
That one block handles both the normal API and the terminal WebSocket path —
no special-casing is needed in Caddy. Still set `FERRY_TRUSTED_PROXIES=127.0.0.1/32,::1/128`.

## Cloudflare Tunnel

`cloudflared` supports WebSockets, so the terminal works. Two things to keep
in mind:
- Cloudflare's free/pro plans cap request bodies around 100 MiB; Ferry's
  default 8 MiB upload chunks stay well under that regardless of file size,
  so large uploads work fine through the tunnel.
- A tunnel alone is not access control — anyone who finds the hostname can
  hit the login page. Put **Cloudflare Access** in front of it for another
  authentication layer, especially since the terminal feature is a full
  shell behind that login.

`~/.cloudflared/config.yml`:
```yaml
tunnel: <tunnel-id>
credentials-file: /etc/cloudflared/<tunnel-id>.json

ingress:
  - hostname: files.example.com
    service: http://127.0.0.1:8080
  - service: http_status:404
```
Set `FERRY_TRUSTED_PROXIES` to cloudflared's local source (normally
`127.0.0.1/32`) and `FERRY_ORIGINS=https://files.example.com`.

## Do not skip HTTPS

Ferry's session cookie and CSRF token are only as safe as the transport.
Running Ferry reachable over plain HTTP means:
- login credentials and the session cookie travel in clear text,
- **the terminal is a live, unencrypted shell session** — every keystroke
  and every byte of output (including anything you `cat`, `grep`, or paste)
  is visible to anyone on the network path.

Always terminate TLS at the proxy (or set `FERRY_TLS_CERT`/`FERRY_TLS_KEY`
if you have no proxy) before exposing Ferry beyond `localhost` or a private
network you fully trust.
