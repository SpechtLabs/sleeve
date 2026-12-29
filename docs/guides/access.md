---
title: Open it to yourself only
icon: mdi:lock
order: 3
createTime: 2026/12/28 23:50:00
permalink: /guides/access/
---

sleeve can rearrange your music, so it has to know who's asking. Either it signs people in itself, with an OpenID Connect provider, or it believes a proxy in front of it. The container helps: it only listens on `127.0.0.1`.

::: danger Don't publish port 8337
Without a [sign-in of its own](#let-sleeve-sign-people-in), sleeve believes the header that says who you are. Whoever reaches the port directly can write that header.

That includes every program on the same machine, and every container with `network_mode: host`. If you don't trust all of them, set up the sign-in.
:::

## With Tailscale Serve

Tailscale Serve terminates HTTPS, passes requests on, and adds the login of the person asking. It also removes that header if somebody sends their own.

### On a port of the machine

```shell
sudo tailscale serve --bg --https=8337 http://127.0.0.1:8337
```

The page is at `https://<machine>.<tailnet>.ts.net:8337`. On a Synology NAS the command is `/var/packages/Tailscale/target/bin/tailscale`.

### Under a name of its own

A [Tailscale Service](https://tailscale.com/kb/1552/tailscale-services) gives you `https://sleeve.<tailnet>.ts.net` without a port. The machine needs a tag for this.

1. In the admin console, under **Services**, define `sleeve` with the endpoint `tcp:443`. That's the port people open, not the container's.
2. On the machine, run:

   ```shell
   sudo tailscale serve --service=svc:sleeve --https=443 http://127.0.0.1:8337
   ```

3. Approve the machine on the service's page, or let an [auto approver](https://tailscale.com/kb/1337/policy-syntax#autoapprovers) in your policy do it.

If the console says *some required ports are missing*, the service lists another port than the machine serves. The machine gets no traffic until the two agree.

### Tell sleeve about it

In `.env`:

```shell
SLEEVE_USERS=you@example.com
SLEEVE_ORIGINS=https://sleeve.your-tailnet.ts.net
```

`SLEEVE_USERS` is your Tailscale login; separate several with commas. `SLEEVE_ORIGINS` is the address you open, with a port if there is one. Run `docker compose up -d` afterwards. A plain restart doesn't read `.env` again.

Your tailnet's policy has to allow the connection too.

## Let sleeve sign people in

With an OpenID Connect provider, sleeve checks a signed token instead of a header. [tsidp](https://github.com/tailscale/tsidp) is one for your tailnet: it knows you by your device, so there's no password to type. Any other provider works too, for example Authelia, Authentik or Keycloak.

You still need HTTPS in front of sleeve, as above.

1. Create a client for sleeve at the provider. With tsidp, open `https://idp.your-tailnet.ts.net`. The redirect address is

   ```text
   https://sleeve.your-tailnet.ts.net/auth/callback
   ```

2. Put the client into `.env`:

   ```shell
   SLEEVE_ORIGINS=https://sleeve.your-tailnet.ts.net
   SLEEVE_OIDC_ISSUER=https://idp.your-tailnet.ts.net
   SLEEVE_OIDC_CLIENT_ID=…
   SLEEVE_OIDC_CLIENT_SECRET=…
   SLEEVE_OIDC_GROUPS=sleeve-users
   ```

3. Run `docker compose up -d`.

`SLEEVE_OIDC_GROUPS` lets in everybody whose token lists one of these names under `groups`. If your provider has no groups, name the people in `SLEEVE_USERS` instead, by their email address or user name. You need at least one of the two; both together work as well.

tsidp takes groups from your tailnet's policy. This grant puts one into the tokens of `group:family`:

```json
{
  "src": ["group:family"],
  "dst": ["tag:tsidp"],
  "ip": ["tcp:443"],
  "app": {
    "tailscale.com/cap/tsidp": [
      { "extraClaims": { "groups": ["sleeve-users"] }, "includeInUserInfo": true }
    ]
  }
}
```

A sign-in lasts 30 days in that browser. If you take somebody out of the group, they stay signed in for that long, unless they can't reach the page any more. While the provider is down, nobody new can sign in; everybody else carries on, and so does the work.

## With another proxy

Any reverse proxy with a login works, for example Caddy or Traefik with an authentication service.

- Let the proxy require the login for every path, and leave `SLEEVE_USERS` empty.
- Or let it set `Tailscale-User-Login` to the name of the person, and always overwrite what the client sent. sleeve then checks `SLEEVE_USERS`.
- Set `SLEEVE_ORIGINS` to the public address if the proxy changes the `Host` header.
- Allow large uploads and don't buffer them. A CD in one file is 400 MB.
- Don't buffer responses under `/api/events`. That's how the page stays current.

## Check it worked

Open the address. The bottom left says **Connected. All quiet.** Ask sleeve directly on the server and you're nobody:

```shell
curl -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8337/api/state
```

With `SLEEVE_USERS` set, that prints `403`. With a sign-in, it prints `401`.
