---
title: Open it to yourself only
icon: mdi:lock
order: 3
createTime: 2026/12/28 23:50:00
permalink: /guides/access/
---

sleeve has no login of its own. It can rearrange your music, so put something in front of it that knows who's asking. The container helps: it only listens on `127.0.0.1`.

::: danger Don't publish port 8337
sleeve believes the header that says who you are. Whoever reaches the port directly can write that header.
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

With `SLEEVE_USERS` set, that prints `403`.
